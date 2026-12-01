package tos

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

const (
	signPolicyDate                  = "x-tos-date"
	signPolicyCredential            = "x-tos-credential"
	signPolicyAlgorithm             = "x-tos-algorithm"
	signPolicySecurityToken         = "x-tos-security-token"
	signPolicyExpiration            = "expiration"
	signConditionContentLengthRange = "content-length-range"
	signConditionBucket             = "bucket"
	signConditionKey                = "key"
	signConditions                  = "conditions"
	unknowUserAgentField            = "undefined"
	maxPreSignExpires               = 604800 // 7 day
	defaultSignExpires              = 3600   // 1 hour
)

// Client TOS Client
// use NewClient to create a new Client
//
// example:
//
//	client, err := NewClient(endpoint, WithCredentials(credentials), WithRegion(region))
//	if err != nil {
//	   // ...
//	}
//	// do something
//
// if you only access the public bucket:
//
//	client, err := NewClient(endpoint)
//	// do something
//
// Deprecated: use ClientV2 instead
type Client struct {
	mu                           sync.RWMutex
	scheme                       string
	host                         string
	urlMode                      urlMode
	userAgent                    string
	controlEndpoint              string
	controlScheme                string
	credentials                  Credentials // nullable
	signer                       Signer      // nullable
	transport                    Transport
	recognizer                   ContentTypeRecognizer
	config                       Config
	retry                        *retryer
	enableCRC                    bool
	logger                       Logger
	isCustomDomain               bool
	isBucketCAPDomain            bool
	disableEncodingMeta          bool
	except100ContinueThreshold   int64
	baseClient                   *baseClient
	disableTrailerHeader         bool
	userAgentProductName         string
	userAgentSoftName            string
	userAgentSoftVersion         string
	userAgentCustomizedKeyValues map[string]string
	clientCrt                    string
	clientKey                    string
	caCrt                        string
	followRedirectTimes          int64
}

// ClientV2 TOS ClientV2
// use NewClientV2 to create a new ClientV2
//
// example:
//
//	client, err := NewClientV2(endpoint, WithCredentials(credentials), WithRegion(region))
//	if err != nil {
//	   // ...
//	}
//	// do something
//
// if you only access the public bucket:
//
//	client, err := NewClientV2(endpoint)
//	// do something
type ClientV2 struct {
	Client

	bucketTypeCache *sync.Map
}

type bucketTypeCache struct {
	bucketType  enum.BucketType
	expiresTime time.Time
}

func (cli *ClientV2) getBucketType(ctx context.Context, bucketName string) (enum.BucketType, error) {
	btCache, exist := cli.bucketTypeCache.Load(bucketName)
	if exist {
		bt := btCache.(bucketTypeCache)
		if time.Now().Before(bt.expiresTime) {
			return bt.bucketType, nil
		}
	}

	resp, err := cli.HeadBucket(ctx, &HeadBucketInput{
		Bucket: bucketName,
	})
	if err != nil {
		return "", err
	}
	cli.bucketTypeCache.Store(bucketName, bucketTypeCache{bucketType: resp.BucketType, expiresTime: time.Now().Add(time.Minute * 15)})
	return resp.BucketType, nil

}

// Close releases resources held by the client, including idle connections,
// in-flight DNS refreshes, and credential refreshers.
func (cli *Client) Close() {
	cli.mu.Lock()
	defer cli.mu.Unlock()

	if t, ok := cli.transport.(*DefaultTransport); ok {
		if h, ok := t.client.Transport.(*http.Transport); ok {
			h.CloseIdleConnections()
		}
		if t.resolver != nil {
			t.resolver.Close()
		}
	}

	// stop background credentials refresh if present
	if pc, ok := cli.credentials.(*providerBackedCredentials); ok {
		pc.Stop()
	}

}

func (cli *ClientV2) Close() {
	cli.Client.Close()
}

func (cli *ClientV2) SetHTTPTransport(transport http.RoundTripper) {
	cli.transport = newDefaultTranposrtWithHTTPTransport(transport)
}

// RefreshEndpointRegion update Endpoint/Region, Endpoint or Region can be empty, return value represents whether update is successful
func (cli *ClientV2) RefreshEndpointRegion(endpoint string, region string) bool {
	if len(endpoint) == 0 && len(region) == 0 {
		return false
	}

	cli.mu.Lock()
	defer cli.mu.Unlock()

	if len(endpoint) > 0 {
		if isInvalidEndpoint(endpoint) {
			return false
		}
		if cli.isBucketCAPDomain && validateBucketCAPEndpoint(endpoint) != nil {
			return false
		}
		cli.config.Endpoint = endpoint
		cli.scheme, cli.host, cli.urlMode = schemeHost(endpoint)
	}

	if len(region) > 0 {
		cli.config.Region = region
		if cli.credentials != nil {
			signer := NewSignV4(cli.credentials, region)
			signer.WithSignLogger(cli.logger)
			cli.signer = signer
		}
	}
	return true
}

// RefreshCredentials update AK/SK/SecurityToken, SecurityToken can be empty, return value represents whether update is successful
func (cli *ClientV2) RefreshCredentials(ak string, sk string, securityToken string) bool {
	if len(ak) == 0 || len(sk) == 0 {
		return false
	}

	cli.mu.Lock()
	defer cli.mu.Unlock()

	cred := NewStaticCredentials(ak, sk)
	if len(securityToken) > 0 {
		cred.WithSecurityToken(securityToken)
	}

	// stop background credentials refresh if present
	if pc, ok := cli.credentials.(*providerBackedCredentials); ok {
		pc.Stop()
	}

	cli.credentials = cred

	if len(cli.config.Region) > 0 {
		signer := NewSignV4(cred, cli.config.Region)
		signer.WithSignLogger(cli.logger)
		cli.signer = signer
	}
	return true
}

type ClientOption func(*Client)

// WithControlEndpoint set control endpoint
func WithControlEndpoint(controlEndpoint string) ClientOption {
	return func(client *Client) {
		scheme, host, _ := schemeHost(controlEndpoint)
		client.controlEndpoint = host
		client.controlScheme = scheme
	}
}

// WithCredentials set Credentials
//
// see StaticCredentials, WithoutSecretKeyCredentials and FederationCredentials
func WithCredentials(credentials Credentials) ClientOption {
	return func(client *Client) {
		client.credentials = credentials
	}
}

func WithDisableEncodingMeta(disable bool) ClientOption {
	return func(client *Client) {
		client.disableEncodingMeta = disable
	}
}

// WithEnableVerifySSL set whether a client verifies the server's certificate chain and host name.
func WithEnableVerifySSL(enable bool) ClientOption {
	skip := !enable
	return func(client *Client) {
		client.config.TransportConfig.InsecureSkipVerify = skip
	}
}

// WithRequestTimeout set timeout for single http request
func WithRequestTimeout(timeout time.Duration) ClientOption {
	return func(client *Client) {
		client.config.TransportConfig.ResponseHeaderTimeout = timeout

	}
}

// WithRequestTimeout set timeout for single http request
func WithDisableTrailerHeader(disableTrailerHeader bool) ClientOption {
	return func(client *Client) {
		client.disableTrailerHeader = disableTrailerHeader

	}
}

// WithLogger sets the tos sdk logger
func WithLogger(logger Logger) ClientOption {
	return func(client *Client) {
		client.logger = logger
	}
}

// WithConnectionTimeout set timeout for constructing connection
func WithConnectionTimeout(timeout time.Duration) ClientOption {
	return func(client *Client) {
		client.config.TransportConfig.DialTimeout = timeout
	}
}

// WithExcept100ContinueThreshold set threshold for 100 continue
func WithExcept100ContinueThreshold(threshold int64) ClientOption {
	return func(client *Client) {
		client.except100ContinueThreshold = threshold
	}
}

// WithProxy set http Proxy for tos client
func WithProxy(proxy *Proxy) ClientOption {
	return func(client *Client) {
		client.config.TransportConfig.Proxy = proxy
	}
}

func WithProxyFunc(proxyFunc func(*http.Request) (*url.URL, error)) ClientOption {
	return func(client *Client) {
		client.config.TransportConfig.ProxyFunc = proxyFunc
	}
}

// WithMaxConnections set maximum number of http connections
func WithMaxConnections(max int) ClientOption {
	return func(client *Client) {
		client.config.TransportConfig.MaxIdleConns = max
		client.config.TransportConfig.MaxIdleConnsPerHost = max
		client.config.TransportConfig.MaxConnsPerHost = max
	}

}

// WithIdleConnTimeout set max idle time of a http connection
func WithIdleConnTimeout(timeout time.Duration) ClientOption {
	return func(client *Client) {
		client.config.TransportConfig.IdleConnTimeout = timeout
	}
}

// WithUserAgentSuffix set suffix of user-agent
func WithUserAgentSuffix(suffix string) ClientOption {
	return func(client *Client) {
		client.userAgent = strings.Join([]string{client.userAgent, suffix}, " ")
	}
}

// WithDNSCacheTime set dnsCacheTime in Minute
func WithDNSCacheTime(dnsCacheTime int) ClientOption {
	return func(client *Client) {
		client.config.TransportConfig.DNSCacheTime = time.Minute * time.Duration(dnsCacheTime)
	}
}

// WithEnableCRC set if check crc after uploading object.
// Checking crc is enabled by default.
func WithEnableCRC(enableCRC bool) ClientOption {
	return func(client *Client) {
		client.enableCRC = enableCRC
	}
}

// // WithMaxRetryCount set MaxRetryCount
func WithMaxRetryCount(retryCount int) ClientOption {
	return func(client *Client) {
		if client.retry != nil {
			client.retry.SetBackoff(exponentialBackoff(retryCount, DefaultRetryBackoffBase))
		}
	}
}

func WithCustomDomain(isCustomDomain bool) ClientOption {
	return func(client *Client) {
		client.isCustomDomain = isCustomDomain
	}
}

// WithBucketCAPDomain treats endpoint as a bucket CAP template containing {bucket}.
// It cannot be combined with WithCustomDomain(true).
func WithBucketCAPDomain(enabled bool) ClientOption {
	return func(client *Client) { client.isBucketCAPDomain = enabled }
}

// WithTransport set Transport
//
// Deprecated: this function is Deprecated.
// If you want to set http.Transport use WithHTTPTransport instead
func WithTransport(transport Transport) ClientOption {
	return func(client *Client) {
		client.transport = transport
	}
}

// WithHTTPTransport set Transport of http.Client
func WithHTTPTransport(transport http.RoundTripper) ClientOption {
	return func(client *Client) {
		client.transport = newDefaultTranposrtWithHTTPTransport(transport)
	}
}

// WithTransportConfig set TransportConfig
func WithTransportConfig(config *TransportConfig) ClientOption {
	return func(client *Client) {
		// client.config never be nil
		client.config.TransportConfig = *config
	}
}

// WithSocketTimeout set read-write timeout
func WithSocketTimeout(readTimeout, writeTimeout time.Duration) ClientOption {
	return func(client *Client) {
		client.config.TransportConfig.ReadTimeout = readTimeout
		client.config.TransportConfig.WriteTimeout = writeTimeout
	}
}

// WithRegion set region
func WithRegion(region string) ClientOption {
	return func(client *Client) {
		// client.config never be nil
		client.config.Region = region
		if endpoint, ok := SupportedRegion()[region]; ok {
			if len(client.config.Endpoint) == 0 {
				client.config.Endpoint = endpoint
			}
		}
	}
}

// WithSigner for self-defined Signer
func WithSigner(signer Signer) ClientOption {
	return func(client *Client) {
		client.signer = signer
	}
}

// WithPathAccessMode url mode is path model or default mode
//
// Deprecated: This option is deprecated. Setting PathAccessMode will be ignored silently.
func WithPathAccessMode(pathAccessMode bool) ClientOption {
	return func(client *Client) {
	}
}

// WithAutoRecognizeContentType set to recognize Content-Type or not, the default is enabled.
func WithAutoRecognizeContentType(enable bool) ClientOption {
	return func(client *Client) {
		if enable {
			client.recognizer = ExtensionBasedContentTypeRecognizer{}
		} else {
			client.recognizer = EmptyContentTypeRecognizer{}
		}
	}
}

func WithUserAgentProductName(userAgentProductName string) ClientOption {
	return func(client *Client) {
		client.userAgentProductName = userAgentProductName
	}
}

func WithUserAgentSoftName(userAgentSoftName string) ClientOption {
	return func(client *Client) {
		client.userAgentSoftName = userAgentSoftName
	}
}

func WithUserAgentSoftVersion(userAgentSoftVersion string) ClientOption {
	return func(client *Client) {
		client.userAgentSoftVersion = userAgentSoftVersion
	}
}

func WithUserAgentCustomizedKeyValues(userAgentCustomizedKeyValues map[string]string) ClientOption {
	return func(client *Client) {
		client.userAgentCustomizedKeyValues = userAgentCustomizedKeyValues
	}
}

func WithCaCrt(caCrt string) ClientOption {
	return func(client *Client) {
		client.caCrt = caCrt
	}
}

func WithClientCrt(clientCrt string, clientKey string) ClientOption {
	return func(client *Client) {
		client.clientCrt = clientCrt
		client.clientKey = clientKey
	}
}

func WithFollowRedirectTimes(followRedirectTimes int64) ClientOption {
	return func(client *Client) {
		client.followRedirectTimes = followRedirectTimes
	}
}

// WithContentTypeRecognizer set ContentTypeRecognizer to recognize Content-Type,
// the default is ExtensionBasedContentTypeRecognizer
func WithContentTypeRecognizer(recognizer ContentTypeRecognizer) ClientOption {
	return func(client *Client) {
		client.recognizer = recognizer
	}
}

// With the HighLatencyLogThreshold set and assuming the unit is in kilobytes (KB)
func WithHighLatencyLogThreshold(highLatencyLogThreshold int) ClientOption {
	return func(client *Client) {
		client.config.TransportConfig.HighLatencyLogThreshold = &highLatencyLogThreshold
	}
}

func schemeHost(endpoint string) (scheme string, host string, urlMode urlMode) {
	if strings.HasPrefix(endpoint, "https://") {
		scheme = "https"
		host = endpoint[len("https://"):]
	} else if strings.HasPrefix(endpoint, "http://") {
		scheme = "http"
		host = endpoint[len("http://"):]
	} else {
		scheme = "https"
		host = endpoint
	}
	urlMode = urlModeDefault
	hostWithoutPort, _, _ := net.SplitHostPort(host)
	if net.ParseIP(host) != nil || net.ParseIP(hostWithoutPort) != nil {
		urlMode = urlModePath
	}

	return scheme, host, urlMode
}

func initClient(client *Client, endpoint string, options ...ClientOption) error {
	client.config.Endpoint = endpoint
	for _, option := range options {
		option(client)
	}
	if client.isBucketCAPDomain {
		if client.isCustomDomain {
			return newTosClientError("bucket CAP and custom domain modes are mutually exclusive", nil)
		}
		if err := validateBucketCAPEndpoint(client.config.Endpoint); err != nil {
			return err
		}
	}
	client.scheme, client.host, client.urlMode = schemeHost(client.config.Endpoint)
	if len(client.config.Region) == 0 {
		if region, ok := SupportedEndpoint()[client.host]; ok {
			client.config.Region = region
		}
	}

	if len(client.controlEndpoint) == 0 {
		if controlEndpoint, ok := SupportedControlRegion()[client.config.Region]; ok {
			client.controlEndpoint = controlEndpoint
			client.controlScheme = "https"
		}
	}

	if client.transport == nil {
		if client.caCrt != "" && client.config.TransportConfig.RootCAs == nil {
			caPEM, err := ioutil.ReadFile(client.caCrt)
			if err != nil {
				return fmt.Errorf("failed to read CA certificate: %s", err.Error())
			}
			pool := x509.NewCertPool()
			if !pool.AppendCertsFromPEM(caPEM) {
				return fmt.Errorf("failed to parse CA certificate")
			}
			client.config.TransportConfig.RootCAs = pool
		}

		if client.clientKey != "" && client.clientCrt != "" && client.config.TransportConfig.Certificate == nil {
			cliCert, err := tls.LoadX509KeyPair(client.clientCrt, client.clientKey)
			if err != nil {
				return fmt.Errorf("failed to load client certificate: %s", err.Error())
			}
			client.config.TransportConfig.Certificate = &cliCert
		}

		client.config.TransportConfig.FollowRedirectTimes = client.followRedirectTimes
		transport := NewDefaultTransport(&client.config.TransportConfig)
		transport.WithDefaultTransportLogger(client.logger)
		client.transport = transport
	}
	if cred := client.credentials; cred != nil && client.signer == nil {
		if len(client.config.Region) == 0 {
			return newTosClientError("tos: missing Region option", nil)
		}
		signer := NewSignV4(cred, client.config.Region)
		signer.WithSignLogger(client.logger)
		client.signer = signer
	}
	return nil
}

func buildUserAgent(productName string, softName string, softVersion string, customTag map[string]string) string {

	if productName == "" && softName == "" && softVersion == "" {
		return fmt.Sprintf("ve-tos-go-sdk/%s (%s/%s;%s)", Version, runtime.GOOS, runtime.GOARCH, runtime.Version())
	}
	if productName == "" {
		productName = unknowUserAgentField
	}

	if softName == "" {
		softName = unknowUserAgentField
	}
	if softVersion == "" {
		softVersion = unknowUserAgentField
	}

	userAgent := fmt.Sprintf("ve-tos-go-sdk/%s (%s/%s;%s)", Version, runtime.GOOS, runtime.GOARCH, runtime.Version())
	userAgent += fmt.Sprintf(" -- %s/%s/%s ", productName, softName, softVersion)
	if len(customTag) > 0 {
		// 为保证 UA 稳定性，按键名排序输出 customTag
		keys := make([]string, 0, len(customTag))
		for k := range customTag {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		userAgent += "("
		for _, k := range keys {
			userAgent += fmt.Sprintf("%s/%s;", k, customTag[k])
		}
		userAgent += ")"
	}
	return userAgent
}

// NewClient create a new Tos Client
//
//	endpoint: access endpoint
//	options: WithCredentials set Credentials
//	  WithRegion set region, this is required if WithCredentials is used
//	  WithSocketTimeout set read-write timeout
//	  WithTransportConfig set TransportConfig
//	  WithTransport set self-defined Transport
func NewClient(endpoint string, options ...ClientOption) (*Client, error) {
	client := Client{
		recognizer:                 ExtensionBasedContentTypeRecognizer{},
		config:                     defaultConfig(),
		retry:                      newRetryer([]time.Duration{}),
		except100ContinueThreshold: enum.DefaultExcept100ContinueThreshold,
		disableTrailerHeader:       true,
	}
	client.retry.SetJitter(0.25)
	err := initClient(&client, endpoint, options...)
	if err != nil {
		return nil, err
	}
	client.baseClient = newBaseClient(&client)
	client.userAgent = buildUserAgent(client.userAgentProductName, client.userAgentSoftName, client.userAgentSoftVersion, client.userAgentCustomizedKeyValues)
	return &client, nil
}

func isInvalidEndpoint(endpoint string) bool {
	for _, s3Endpoint := range getS3Endpoints() {
		if strings.HasSuffix(endpoint, s3Endpoint) {
			return true
		}
	}
	return false
}

// NewClientV2 create a new Tos ClientV2
//
//	endpoint: access endpoint
//	options: WithCredentials set Credentials
//	  WithRegion set region, this is required if WithCredentials is used.
//	  If Region is supported and the Endpoint parameter is not set, the Endpoint will be resolved automatically
//	  WithSocketTimeout set read-write timeout
//	  WithTransportConfig set TransportConfig
//	  WithTransport set self-defined Transport
//	  WithLogger set self-defined Logger
//	  WithEnableCRC set CRC switch.
//	  WithMaxRetryCount  set Max Retry Count
func NewClientV2(endpoint string, options ...ClientOption) (*ClientV2, error) {

	if isInvalidEndpoint(endpoint) {
		return nil, InvalidS3Endpoint
	}

	client := ClientV2{
		Client: Client{
			recognizer:                 ExtensionBasedContentTypeRecognizer{},
			config:                     defaultConfig(),
			retry:                      newRetryer(exponentialBackoff(DefaultRetryTime, DefaultRetryBackoffBase)),
			userAgent:                  fmt.Sprintf("ve-tos-go-sdk/%s (%s/%s;%s)", Version, runtime.GOOS, runtime.GOARCH, runtime.Version()),
			enableCRC:                  true,
			except100ContinueThreshold: enum.DefaultExcept100ContinueThreshold,
			disableTrailerHeader:       true,
		},
		bucketTypeCache: &sync.Map{},
	}
	client.retry.SetJitter(0.25)
	err := initClient(&client.Client, endpoint, options...)
	if err != nil {
		return nil, err
	}
	client.baseClient = newBaseClient(&client.Client)
	client.userAgent = buildUserAgent(client.userAgentProductName, client.userAgentSoftName, client.userAgentSoftVersion, client.userAgentCustomizedKeyValues)
	return &client, nil
}

func (cli *Client) newBuilder(bucket, object string, options ...Option) *requestBuilder {
	cli.mu.RLock()
	defer cli.mu.RUnlock()
	rb := &requestBuilder{
		Signer:              cli.signer,
		Scheme:              cli.scheme,
		Host:                cli.host,
		Bucket:              bucket,
		Object:              object,
		URLMode:             cli.urlMode,
		Query:               make(url.Values),
		Header:              make(http.Header),
		OnRetry:             func(req *Request) error { return nil },
		Classifier:          StatusCodeClassifier{},
		IsCustomDomain:      cli.isCustomDomain,
		IsBucketCAPDomain:   cli.isBucketCAPDomain,
		DisableEncodingMeta: cli.disableEncodingMeta,
	}
	rb.Header.Set(HeaderUserAgent, cli.userAgent)
	if typ := cli.recognizer.ContentType(object); len(typ) > 0 {
		rb.Header.Set(HeaderContentType, typ)
	}
	for _, option := range options {
		option(rb)
	}
	rb.Retry = cli.retry
	return rb
}

func (cli *Client) newControlBuilder(accountId string, options ...Option) *requestBuilder {
	cli.mu.RLock()
	defer cli.mu.RUnlock()
	rb := &requestBuilder{
		Signer:     cli.signer,
		Scheme:     cli.controlScheme,
		Host:       accountId + "." + cli.controlEndpoint,
		AccountID:  accountId,
		Query:      make(url.Values),
		Header:     make(http.Header),
		OnRetry:    func(req *Request) error { return nil },
		Classifier: StatusCodeClassifier{},
	}
	rb.Header.Set(HeaderUserAgent, cli.userAgent)
	for _, option := range options {
		option(rb)
	}
	rb.Retry = cli.retry
	return rb
}

func (cli *Client) roundTrip(ctx context.Context, req *Request, expectedCode int, expectedCodes ...int) (*Response, error) {
	res, err := cli.transport.RoundTrip(ctx, req)
	if err != nil {
		return nil, err
	}
	readBody := req.Method != http.MethodHead
	if err = checkError(res, readBody, expectedCode, expectedCodes...); err != nil {
		return nil, err
	}
	return res, nil
}

func (cli *Client) roundTripperWithSlowLog(expectedCode int, expectedCodes ...int) roundTripper {
	return func(ctx context.Context, req *Request) (*Response, error) {
		req.enableSlowLog = true
		resp, err := cli.roundTrip(ctx, req, expectedCode, expectedCodes...)
		return resp, err
	}
}

func (cli *Client) roundTripper(expectedCode int, expectedCodes ...int) roundTripper {
	return func(ctx context.Context, req *Request) (*Response, error) {
		resp, err := cli.roundTrip(ctx, req, expectedCode, expectedCodes...)
		return resp, err
	}
}

// PreSignedURL return pre-signed url
//
//	 httpMethod: HTTP method, {
//	   PutObject: http.MethodPut
//	   GetObject: http.MethodGet
//	   HeadObject: http.MethodHead
//	   DeleteObject: http.MethodDelete
//	 },
//	 bucket: the bucket name
//	 objectKey: the object name
//	 ttl: the time-to-live of signed URL
//	 options: WithVersionID the version id of the object
//	Deprecated: use PreSignedURL of ClientV2 instead
func (cli *Client) PreSignedURL(httpMethod string, bucket, objectKey string, ttl time.Duration, options ...Option) (string, error) {

	return cli.newBuilder(bucket, objectKey, options...).
		PreSignedURL(httpMethod, ttl, nil)
}

// PreSignedURL return pre-signed url
func (cli *ClientV2) PreSignedURL(input *PreSignedURLInput) (*PreSignedURLOutput, error) {
	rb := cli.newBuilder(input.Bucket, input.Key)
	if input.IsCustomDomain != nil {
		rb.IsCustomDomain = *input.IsCustomDomain
	}
	if input.AlternativeEndpoint != "" {
		schema, host, _ := schemeHost(input.AlternativeEndpoint)
		rb.Host = host
		rb.Scheme = schema
	}
	for k, v := range input.Header {
		rb.WithHeader(k, v)
	}
	for k, v := range input.Query {
		rb.WithQuery(k, v)
	}
	if input.Expires == 0 {
		input.Expires = defaultPreSignedURLExpires
	}
	var extraHeader map[string]string
	if input.IsSignedAllHeaders {
		extraHeader = input.Header
	}

	signedURL, err := rb.PreSignedURL(string(input.HTTPMethod), time.Second*time.Duration(input.Expires), extraHeader)
	if err != nil {
		return nil, err
	}
	signed := make(map[string]string)
	for k := range rb.Header {
		signed[k] = rb.Header.Get(k)
	}
	output := &PreSignedURLOutput{
		SignedUrl:    signedURL,
		SignedHeader: signed,
	}
	return output, nil
}

func (cli *ClientV2) PreSignedPostSignature(ctx context.Context, input *PreSingedPostSignatureInput) (*PreSingedPostSignatureOutput, error) {
	algorithm := signPrefix
	postPolicy := make(map[string]interface{})
	cli.mu.RLock()
	cred := cli.credentials.Credential()
	region := cli.config.Region
	cli.mu.RUnlock()
	date := UTCNow()
	if input.Expires == 0 {
		input.Expires = defaultSignExpires
	}

	postPolicy[signPolicyExpiration] = date.Add(time.Second * time.Duration(input.Expires)).Format(serverTimeFormat)

	cond := make([]interface{}, 0)
	credential := fmt.Sprintf("%s/%s/%s/tos/request", cred.AccessKeyID, date.Format(yyMMdd), region)
	cond = append(cond, map[string]string{signPolicyAlgorithm: algorithm})
	cond = append(cond, map[string]string{signPolicyCredential: credential})
	cond = append(cond, map[string]string{signPolicyDate: date.Format(iso8601Layout)})

	if cred.SecurityToken != "" {
		cond = append(cond, map[string]string{signPolicySecurityToken: cred.SecurityToken})
	}

	if input.Bucket != "" {
		cond = append(cond, map[string]string{signConditionBucket: input.Bucket})
	}

	if input.Key != "" {
		cond = append(cond, map[string]string{signConditionKey: input.Key})
	}

	for _, condition := range input.Conditions {
		if condition.Operator != nil {
			cond = append(cond, []string{*condition.Operator, "$" + condition.Key, condition.Value})
		} else {
			cond = append(cond, map[string]string{condition.Key: condition.Value})

		}
	}
	if input.ContentLengthRange != nil {
		cond = append(cond, []interface{}{signConditionContentLengthRange, input.ContentLengthRange.RangeStart, input.ContentLengthRange.RangeEnd})
	}

	for _, condition := range input.MultiValuesConditions {
		cond = append(cond, []interface{}{
			condition.Operator, condition.Key, condition.Values,
		})
	}

	postPolicy[signConditions] = cond
	originPolicy, err := json.Marshal(postPolicy)
	if err != nil {
		return nil, InvalidMarshal
	}
	signK := SigningKey(&SigningKeyInfo{
		Date:       date.Format(yyMMdd),
		Region:     region,
		Credential: &cred,
	})
	policy := base64.StdEncoding.EncodeToString(originPolicy)
	return &PreSingedPostSignatureOutput{
		OriginPolicy: string(originPolicy),
		Policy:       policy,
		Algorithm:    signPrefix,
		Credential:   credential,
		Date:         date.Format(iso8601Layout),
		Signature:    hex.EncodeToString(hmacSHA256(signK, []byte(policy))),
	}, nil

}

func (cli *ClientV2) FetchObjectV2(ctx context.Context, input *FetchObjectInputV2) (*FetchObjectOutputV2, error) {
	if err := isValidKey(input.Key); err != nil {
		return nil, err
	}
	if err := isValidStorageClass(input.StorageClass); len(input.StorageClass) > 0 && err != nil {
		return nil, InvalidStorageClass
	}

	if err := isValidACL(input.ACL); len(input.ACL) > 0 && err != nil {
		return nil, InvalidACL
	}

	if input.ContentMD5 == "" && input.HexMD5 != "" {
		input.ContentMD5 = input.HexMD5
	}

	data, contentMD5, err := marshalInput("FetchObjectInputV2", &fetchObjectInput{
		URL:           input.URL,
		IgnoreSameKey: input.IgnoreSameKey,
		ContentMD5:    input.ContentMD5,
	})
	if err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, input.Key).
		SetGeneric(input.GenericInput).
		WithQuery("fetch", "").
		WithHeader(HeaderContentMD5, contentMD5).
		WithParams(*input).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodPost, bytes.NewReader(data), cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()
	marshalOut := fetchObjectOutputV2{RequestInfo: res.RequestInfo()}
	if err = marshalOutput(res, &marshalOut); err != nil {
		return nil, err
	}

	if marshalOut.Etag == "" {
		return nil, &TosServerError{
			TosError:    newTosErr(marshalOut.Message, res.RequestUrl, marshalOut.EC, res.RequestInfo().RequestID),
			RequestInfo: res.RequestInfo(),
			Code:        marshalOut.Code,
			HostID:      marshalOut.HostID,
			Resource:    marshalOut.Resource,
			EC:          marshalOut.EC,
			Key:         input.Key,
		}
	}

	output := FetchObjectOutputV2{
		RequestInfo: res.RequestInfo(),
		Etag:        marshalOut.Etag,
	}

	output.VersionID = res.Header.Get(HeaderVersionID)
	output.SSECAlgorithm = res.Header.Get(HeaderSSECustomerAlgorithm)
	output.SSECKeyMD5 = res.Header.Get(HeaderCopySourceSSECKeyMD5)
	return &output, nil
}

func (cli *ClientV2) PutFetchTaskV2(ctx context.Context, input *PutFetchTaskInputV2) (*PutFetchTaskOutputV2, error) {

	if err := isValidKey(input.Key); err != nil {
		return nil, err
	}

	if err := isValidStorageClass(input.StorageClass); len(input.StorageClass) > 0 && err != nil {
		return nil, err
	}

	if err := isValidACL(input.ACL); len(input.ACL) > 0 && err != nil {
		return nil, err
	}

	if input.ContentMD5 == "" && input.HexMD5 != "" {
		input.ContentMD5 = input.HexMD5
	}

	data, contentMD5, err := marshalInput("PutFetchTaskInputV2", putFetchTaskV2Input{
		URL:              input.URL,
		IgnoreSameKey:    input.IgnoreSameKey,
		ContentMD5:       input.ContentMD5,
		Object:           input.Key,
		CallbackUrl:      input.CallbackUrl,
		CallbackHost:     input.CallbackHost,
		CallbackBodyType: input.CallbackBodyType,
		CallbackBody:     input.CallbackBody,
	})
	if err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("fetchTask", "").
		WithHeader(HeaderContentMD5, contentMD5).
		WithParams(*input).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodPost, bytes.NewReader(data), cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()
	output := PutFetchTaskOutputV2{RequestInfo: res.RequestInfo()}
	if err = marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}

func (cli *ClientV2) PreSignedPolicyURL(ctx context.Context, input *PreSingedPolicyURLInput) (*PreSingedPolicyURLOutput, error) {

	if err := isValidBucketName(input.Bucket, input.IsCustomDomain); err != nil {
		return nil, err
	}
	if input.Expires == 0 {
		input.Expires = defaultSignExpires
	}
	cli.mu.RLock()
	resScheme := cli.scheme
	resHost := cli.host
	if input.AlternativeEndpoint != "" {
		resScheme, resHost, _ = schemeHost(input.AlternativeEndpoint)
	}
	isCustomDomain := input.IsCustomDomain
	if cli.isBucketCAPDomain {
		rb := &requestBuilder{Scheme: resScheme, Host: resHost, Bucket: input.Bucket, IsBucketCAPDomain: true, IsCustomDomain: input.IsCustomDomain}
		if err := rb.validateBucketCAPRequest(); err != nil {
			cli.mu.RUnlock()
			return nil, err
		}
		resHost, _ = rb.hostPath()
		isCustomDomain = true // the host has already been expanded; keep the real bucket in the policy
	}

	if cli.credentials == nil {
		cli.mu.RUnlock()
		return &PreSingedPolicyURLOutput{
			bucket:         input.Bucket,
			scheme:         resScheme,
			host:           resHost,
			isCustomDomain: isCustomDomain,
		}, nil
	}

	policyConditions := make(map[string]interface{})
	cred := cli.credentials.Credential()
	region := cli.config.Region
	cli.mu.RUnlock()

	query := make(url.Values)
	date := UTCNow()
	query.Add(v4Expires, strconv.FormatInt(input.Expires, 10))
	// algorithm
	algorithm := signPrefix
	query.Add(v4Algorithm, algorithm)
	// data
	dateQuery := date.Format(iso8601Layout)
	query.Add(v4Date, dateQuery)
	// credential
	credential := fmt.Sprintf("%s/%s/%s/tos/request", cred.AccessKeyID, date.Format(yyMMdd), region)
	query.Add(v4Credential, credential)

	if cred.SecurityToken != "" {
		query.Add(v4SecurityToken, cred.SecurityToken)
	}

	// input conditions
	cond := make([]interface{}, 0)
	for _, condition := range input.Conditions {
		key := condition.Key
		operator := condition.Operator
		if key != "key" {
			return nil, InvalidPreSignedConditions
		}
		if operator != nil && !(*operator == "eq" || *operator == "starts-with") {
			return nil, InvalidPreSignedConditions
		}
		if operator != nil {
			cond = append(cond, []string{*operator, "$" + key, condition.Value})
		} else {
			cond = append(cond, map[string]string{key: condition.Value})
		}
	}
	cond = append(cond, map[string]string{"bucket": input.Bucket})
	policyConditions[signConditions] = cond
	originPolicy, err := json.Marshal(policyConditions)
	if err != nil {
		return nil, InvalidMarshal
	}
	policy := base64.StdEncoding.EncodeToString(originPolicy)
	query.Add("X-Tos-Policy", policy)

	// CanonicalRequest
	const split = byte('\n')
	var buf bytes.Buffer
	var req bytes.Buffer
	req.Grow(512)
	var queryReq = make(KVs, 0, len(query))
	for key, values := range query {
		queryReq = append(queryReq, KV{Key: key, Values: values})
	}
	req.Write(encodeQuery(queryReq))
	req.WriteByte(split)
	req.WriteString(unsignedPayload)
	canonicalStr := req.String()
	// StringToSign
	buf.Grow(len(signPrefix) + 128)

	buf.WriteString(signPrefix)
	buf.WriteByte(split)

	buf.WriteString(date.Format(iso8601Layout))
	buf.WriteByte(split)

	buf.WriteString(date.Format(yyMMdd)) // yyMMdd + '/' + region + '/' + service + '/' + request
	buf.WriteByte('/')
	buf.WriteString(region)

	buf.WriteString("/tos/request")
	buf.WriteByte(split)

	sum := sha256.Sum256([]byte(canonicalStr))
	buf.WriteString(hex.EncodeToString(sum[:]))

	// SigningKey
	signK := SigningKey(&SigningKeyInfo{Date: date.Format(yyMMdd), Region: region, Credential: &cred})
	// Signature
	sign := hmacSHA256(signK, buf.Bytes())
	query.Add(v4Signature, hex.EncodeToString(sign))
	rawQuery := query.Encode()
	// set scheme and host

	return &PreSingedPolicyURLOutput{
		bucket:         input.Bucket,
		SignatureQuery: rawQuery,
		scheme:         resScheme,
		host:           resHost,
		isCustomDomain: isCustomDomain,
	}, nil
}

func (cli *ClientV2) GetFetchTaskV2(ctx context.Context, input *GetFetchTaskV2Input) (*GetFetchTaskV2Output, error) {

	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}
	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("fetchTask", "").
		WithQuery("taskId", input.TaskID).
		WithRetry(nil, StatusCodeClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()
	marshalOut := getFetchTaskV2Output{}
	if err = marshalOutput(res, &marshalOut); err != nil {
		return nil, err
	}

	output := marshalOut.ParseToFetchTaskV2Output(res.RequestInfo())
	return output, nil
}
