package tos

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io/ioutil"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

func capTestResponse(req *http.Request, code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: http.Header{"X-Tos-Request-Id": {"cap-test"}},
		Body: ioutil.NopCloser(strings.NewReader(body)), Request: req}
}

// capTestFixture creates synthetic values; the tests never use real credentials.
func capTestFixture(kind string) string {
	return strings.Join([]string{"cap-sdk-fixture", kind}, "-")
}

func capTestJSON(t *testing.T, value interface{}) string {
	t.Helper()
	data, err := json.Marshal(value)
	require.NoError(t, err)
	return string(data)
}

func TestCAPControlPathValidation(t *testing.T) {
	cases := []struct {
		name, suffix, want string
		invalid            bool
	}{
		{want: "/caps"},
		{name: "cap-test", suffix: "/ip-rules", want: "/caps/cap-test/ip-rules"},
		{name: strings.Repeat("a", 50), want: "/caps/" + strings.Repeat("a", 50)},
		{name: "ab", invalid: true},
		{name: strings.Repeat("a", 51), invalid: true},
		{name: "-cap", invalid: true},
		{name: "cap-", invalid: true},
		{name: "../cap", invalid: true},
		{name: "CAP", invalid: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path, err := capControlPath(tc.name, tc.suffix)
			if tc.invalid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.want, path)
		})
	}
}

func TestCAPCreateNameValidation(t *testing.T) {
	calls := 0
	var sentName string
	c, err := NewClientV2("https://tos-cn-beijing.volces.com", WithRegion("cn-beijing"),
		WithCredentials(NewStaticCredentials(capTestFixture("ak"), capTestFixture("sk"))),
		WithHTTPTransport(requestRoundTripperFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			require.Equal(t, "/caps", r.URL.Path)
			var body map[string]interface{}
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			sentName = body["Name"].(string)
			return capTestResponse(r, 200, `{"Id":"cap-id"}`), nil
		})))
	require.NoError(t, err)
	defer c.Close()
	ctx := context.Background()
	_, err = c.CreateConvergedAccessPoint(ctx, nil)
	require.Same(t, InputIsNilClientError, err)
	for _, name := range []string{"", "ab", strings.Repeat("a", 51), "-cap", "cap-", "../cap", "CAP"} {
		_, err = c.CreateConvergedAccessPoint(ctx, &CreateConvergedAccessPointInput{AccountID: "123", Name: name, NetPlane: "private"})
		require.Error(t, err, name)
	}
	require.Zero(t, calls, "invalid names must be rejected before sending HTTP")
	for _, name := range []string{"abc", strings.Repeat("a", 50)} {
		_, err = c.CreateConvergedAccessPoint(ctx, &CreateConvergedAccessPointInput{AccountID: "123", Name: name, NetPlane: "private"})
		require.NoError(t, err)
		require.Equal(t, name, sentName)
	}
	require.Equal(t, 2, calls)
}

func TestCAPAccountValidation(t *testing.T) {
	calls := 0
	c, err := NewClientV2("https://tos-cn-beijing.volces.com", WithRegion("cn-beijing"),
		WithCredentials(NewStaticCredentials(capTestFixture("ak"), capTestFixture("sk"))),
		WithHTTPTransport(requestRoundTripperFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			return capTestResponse(r, 200, `{}`), nil
		})))
	require.NoError(t, err)
	defer c.Close()
	ctx := context.Background()
	for _, accountID := range []string{"", "abc", "123/../example", "123@example.com", "123#fragment", "123?query", " 123", "123\n"} {
		invocations := []func() error{
			func() error {
				_, err := c.CreateConvergedAccessPoint(ctx, &CreateConvergedAccessPointInput{AccountID: accountID, Name: "cap-test", NetPlane: "private"})
				return err
			},
			func() error {
				_, err := c.GetConvergedAccessPoint(ctx, &GetConvergedAccessPointInput{AccountID: accountID, Name: "cap-test"})
				return err
			},
			func() error {
				_, err := c.ListConvergedAccessPoints(ctx, &ListConvergedAccessPointsInput{AccountID: accountID})
				return err
			},
		}
		for _, invoke := range invocations {
			err := invoke()
			require.Error(t, err, accountID)
			if accountID != "" {
				require.Same(t, InvalidAccountID, err)
			}
		}
	}
	require.Zero(t, calls, "invalid account IDs must be rejected before sending HTTP")
}

func TestCAPConfigurationWireNames(t *testing.T) {
	ipRule := CAPIPRule{Type: "VpcIP", VpcID: "vpc-id", SecurityGroupID: "sg-id", Subnets: []CAPSubnet{{ZoneID: "zone-a", SubnetID: "subnet-id"}}}
	require.JSONEq(t, `{"Type":"VpcIP","VpcId":"vpc-id","SecurityGroupId":"sg-id","Subnets":[{"ZoneId":"zone-a","SubnetId":"subnet-id"}]}`, capTestJSON(t, ipRule))
	endpoint := CAPCustomEndpointRule{Domain: "files.example.com", CertID: "cert-id", RefCapID: "cap-id"}
	require.JSONEq(t, `{"Domain":"files.example.com","CertId":"cert-id","RefCapId":"cap-id"}`, capTestJSON(t, endpoint))
}

func TestCAPControlWireContract(t *testing.T) {
	ctx := context.Background()
	const account = "2100001107"
	pageToken := base64.StdEncoding.EncodeToString([]byte("a+"))
	nextPage := capTestFixture("next-page")
	domainProof := capTestFixture("domain-proof")
	pageQuery := url.Values{"maxResult": {"2"}, "nextToken": {pageToken}}.Encode()
	proofQuery := url.Values{"token": {""}}.Encode()
	getProofQuery := url.Values{"domain": {"files.example.com"}, "token": {""}}.Encode()
	type call func(*ClientV2) error
	cases := []struct {
		name, method, path, query, body, response string
		invoke                                    call
	}{
		{"create", "PUT", "/caps", "", `{"Name":"cap-test","NetPlane":"private"}`, `{"Id":"cap-id","Status":"CREATING","Available":false}`, func(c *ClientV2) error {
			o, e := c.CreateConvergedAccessPoint(ctx, &CreateConvergedAccessPointInput{AccountID: account, Name: "cap-test", NetPlane: "private"})
			if e == nil {
				require.Equal(t, "cap-id", o.ID)
				require.False(t, o.Available)
			}
			return e
		}},
		{"get", "GET", "/caps/cap-test", "", "", `{"Id":"cap-id","Status":"FAILED","Available":true,"Failure":{"Stage":"PRECHECK","Code":"Conflict","Message":"conflict","Retryable":false},"DomainResolution":{"DomainType":"CAPDomain","BucketEndpointTemplate":"{bucket}-bucket-cap-id.example.com"}}`, func(c *ClientV2) error {
			o, e := c.GetConvergedAccessPoint(ctx, &GetConvergedAccessPointInput{AccountID: account, Name: "cap-test"})
			if e == nil {
				require.Equal(t, "Conflict", o.Failure.Code)
				require.NotNil(t, o.Failure.Retryable)
				require.False(t, *o.Failure.Retryable)
				require.NotEmpty(t, o.DomainResolution.BucketEndpointTemplate)
			}
			return e
		}},
		{"list", "GET", "/caps", pageQuery, "", capTestJSON(t, map[string]interface{}{
			"ConvergedAccessPoints": []map[string]string{{"Id": "cap-id"}},
			"IsTruncated":           true, "NextToken": nextPage,
		}), func(c *ClientV2) error {
			o, e := c.ListConvergedAccessPoints(ctx, &ListConvergedAccessPointsInput{AccountID: account, MaxResult: 2, NextToken: pageToken})
			if e == nil {
				require.True(t, o.IsTruncated)
				require.Len(t, o.ConvergedAccessPoints, 1)
				require.Equal(t, nextPage, o.NextToken)
			}
			return e
		}},
		{"delete", "DELETE", "/caps/cap-test", "", "", "", func(c *ClientV2) error {
			_, e := c.DeleteConvergedAccessPoint(ctx, &DeleteConvergedAccessPointInput{AccountID: account, Name: "cap-test"})
			return e
		}},
		{"ip", "PUT", "/caps/cap-test/ip-rules", "", `{"IPRule":{"Type":"ShardVpcIP"}}`, "", func(c *ClientV2) error {
			_, e := c.PutConvergedAccessPointIPRule(ctx, &PutConvergedAccessPointIPRuleInput{AccountID: account, Name: "cap-test", IPRule: CAPIPRule{Type: "ShardVpcIP"}})
			return e
		}},
		{"resource", "PUT", "/caps/cap-test/resources", "", `{"ResourceType":{"Type":"AnyBucket"}}`, "", func(c *ClientV2) error {
			_, e := c.PutConvergedAccessPointResource(ctx, &PutConvergedAccessPointResourceInput{AccountID: account, Name: "cap-test", ResourceType: CAPResource{Type: "AnyBucket"}})
			return e
		}},
		{"dns", "PUT", "/caps/cap-test/domain-resolutions", "", `{"DomainResolution":{"DomainType":"CAPDomain","EnablePublicNetworkResolution":false}}`, "", func(c *ClientV2) error {
			_, e := c.PutConvergedAccessPointDomainResolution(ctx, &PutConvergedAccessPointDomainResolutionInput{AccountID: account, Name: "cap-test", DomainResolution: CAPDomainResolution{DomainType: "CAPDomain"}})
			return e
		}},
		{"objectset", "PUT", "/caps/cap-test/object-sets", "", `{"ObjectSetRule":{"Status":"Enabled"}}`, "", func(c *ClientV2) error {
			_, e := c.PutConvergedAccessPointObjectSet(ctx, &PutConvergedAccessPointObjectSetInput{AccountID: account, Name: "cap-test", ObjectSetRule: CAPObjectSetRule{Status: "Enabled"}})
			return e
		}},
		{"bind", "PUT", "/caps/cap-test/custom-endpoints", "", `{"CustomEndpointRule":{"Domain":"files.example.com","Protocol":"tos"}}`, "", func(c *ClientV2) error {
			_, e := c.PutConvergedAccessPointCustomEndpoint(ctx, &PutConvergedAccessPointCustomEndpointInput{AccountID: account, Name: "cap-test", CustomEndpointRule: CAPCustomEndpointRule{Domain: "files.example.com", Protocol: "tos"}})
			return e
		}},
		{"unbind", "DELETE", "/caps/cap-test/custom-endpoints", "domain=files.example.com", "", "", func(c *ClientV2) error {
			_, e := c.DeleteConvergedAccessPointCustomEndpoint(ctx, &DeleteConvergedAccessPointCustomEndpointInput{AccountID: account, Name: "cap-test", Domain: "files.example.com"})
			return e
		}},
		{"list-custom", "GET", "/caps", "maxResult=1&type=custom-endpoints", "", `{"ConvergedAccessPoints":[],"IsTruncated":false}`, func(c *ClientV2) error {
			_, e := c.ListConvergedAccessPointCustomEndpointCaps(ctx, &ListConvergedAccessPointCustomEndpointCapsInput{AccountID: account, MaxResult: 1})
			return e
		}},
		{"create-proof", "PUT", "/caps/not-created/custom-endpoints", proofQuery, `{"CustomEndpointRule":{"Domain":"files.example.com"}}`, capTestJSON(t, map[string]interface{}{
			"CustomDomainToken": map[string]interface{}{"Domain": "files.example.com", "Token": domainProof, "Verified": false},
		}), func(c *ClientV2) error {
			o, e := c.PutConvergedAccessPointCustomEndpointToken(ctx, &PutConvergedAccessPointCustomEndpointTokenInput{AccountID: account, Name: "not-created", CustomEndpointRule: CAPCustomEndpointRule{Domain: "files.example.com"}})
			if e == nil {
				require.Equal(t, domainProof, o.CustomDomainToken.Token)
			}
			return e
		}},
		{"get-proof", "GET", "/caps/not-created/custom-endpoints", getProofQuery, "", `{"CustomDomainToken":{"Verified":true}}`, func(c *ClientV2) error {
			o, e := c.GetConvergedAccessPointCustomEndpointToken(ctx, &GetConvergedAccessPointCustomEndpointTokenInput{AccountID: account, Name: "not-created", Domain: "files.example.com"})
			if e == nil {
				require.True(t, o.CustomDomainToken.Verified)
			}
			return e
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			creds := NewStaticCredentials(capTestFixture("ak"), capTestFixture("sk"))
			creds.WithSecurityToken(capTestFixture("session"))
			c, e := NewClientV2("https://{bucket}-bucket-cap-id.example.com", WithBucketCAPDomain(true), WithRegion("cn-beijing"), WithControlEndpoint("https://tos-control-cn-beijing.volces.com"), WithCredentials(creds), WithHTTPTransport(requestRoundTripperFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				require.Equal(t, account+".tos-control-cn-beijing.volces.com", r.URL.Host)
				require.Equal(t, tc.method, r.Method)
				require.Equal(t, tc.path, r.URL.Path)
				require.Equal(t, tc.query, r.URL.RawQuery)
				require.Equal(t, account, r.Header.Get("X-Tos-Account-Id"))
				require.Contains(t, r.Header.Get("Authorization"), "x-tos-account-id")
				if tc.body != "" {
					b, e := ioutil.ReadAll(r.Body)
					require.NoError(t, e)
					require.JSONEq(t, tc.body, string(b))
					require.NotEmpty(t, r.Header.Get("Content-MD5"))
				}
				code := 200
				if tc.method == "DELETE" {
					code = 204
				}
				return capTestResponse(r, code, tc.response), nil
			})))
			require.NoError(t, e)
			defer c.Close()
			require.NoError(t, tc.invoke(c))
			require.Equal(t, 1, calls)
		})
	}
}

func TestBucketCAPDomainRouting(t *testing.T) {
	var hosts []string
	c, e := NewClientV2("https://{bucket}-bucket-cap-one.example.com", WithRegion("cn-beijing"), WithCredentials(NewStaticCredentials(capTestFixture("ak"), capTestFixture("sk"))), WithBucketCAPDomain(true), WithHTTPTransport(requestRoundTripperFunc(func(r *http.Request) (*http.Response, error) {
		hosts = append(hosts, r.URL.Host)
		if r.Method == "HEAD" && strings.HasPrefix(r.URL.Host, "source-") {
			return capTestResponse(r, 404, `{"Code":"NoSuchKey","Message":"source is not available through this CAP"}`), nil
		}
		if r.Method == "PUT" {
			require.Equal(t, "/source-bucket/source.txt", r.Header.Get("X-Tos-Copy-Source"))
			return capTestResponse(r, 200, `{"ETag":"etag","LastModified":"2026-11-05T00:00:00Z"}`), nil
		}
		return capTestResponse(r, 200, ""), nil
	})))
	require.NoError(t, e)
	defer c.Close()
	_, e = c.HeadObjectV2(context.Background(), &HeadObjectV2Input{Bucket: "target-bucket", Key: "中文 a.txt"})
	require.NoError(t, e)
	require.Equal(t, "target-bucket-bucket-cap-one.example.com", hosts[0])
	signed, e := c.PreSignedURL(&PreSignedURLInput{HTTPMethod: enum.HttpMethodGet, Bucket: "target-bucket", Key: "中文 a.txt"})
	require.NoError(t, e)
	u, e := url.Parse(signed.SignedUrl)
	require.NoError(t, e)
	require.Equal(t, hosts[0], u.Host)
	require.Equal(t, "/中文 a.txt", u.Path)
	require.Equal(t, "host", u.Query().Get("X-Tos-SignedHeaders"))
	policy, e := c.PreSignedPolicyURL(context.Background(), &PreSingedPolicyURLInput{Bucket: "target-bucket"})
	require.NoError(t, e)
	require.Contains(t, policy.GetSignedURLForList(nil), "https://"+hosts[0]+"/")
	_, e = c.CopyObject(context.Background(), &CopyObjectInput{Bucket: "target-bucket", Key: "target.txt", SrcBucket: "source-bucket", SrcKey: "source.txt"})
	require.NoError(t, e)
	// Deliberately preserve the existing shared-client behavior: source HEAD uses this CAP.
	_, e = c.ResumableCopyObject(context.Background(), &ResumableCopyObjectInput{CreateMultipartUploadV2Input: CreateMultipartUploadV2Input{Bucket: "target-bucket", Key: "target.txt"}, SrcBucket: "source-bucket", SrcKey: "source.txt"})
	require.Error(t, e)
	require.Equal(t, 404, StatusCode(e))
	require.Equal(t, "source-bucket-bucket-cap-one.example.com", hosts[len(hosts)-1])
	require.False(t, c.RefreshEndpointRegion("https://ordinary.example.com", ""))
	require.True(t, c.RefreshEndpointRegion("https://{bucket}-bucket-cap-two.example.com", ""))
	signed, e = c.PreSignedURL(&PreSignedURLInput{HTTPMethod: enum.HttpMethodGet, Bucket: "target-bucket", Key: "a"})
	require.NoError(t, e)
	require.Contains(t, signed.SignedUrl, "target-bucket-bucket-cap-two.example.com")
	_, e = c.PreSignedURL(&PreSignedURLInput{HTTPMethod: enum.HttpMethodGet, Bucket: strings.Repeat("a", 63), Key: "a"})
	require.Error(t, e)
}

func TestBucketCAPInvalidConfiguration(t *testing.T) {
	for _, endpoint := range []string{"https://ordinary.example.com", "https://{bucket}.{bucket}.example.com", "https://example.com/{bucket}", "https://{bucket}.example.com?x=1", "http://192.0.2.1"} {
		_, e := NewClientV2(endpoint, WithBucketCAPDomain(true))
		require.Error(t, e)
	}
	_, e := NewClientV2("{bucket}.example.com", WithBucketCAPDomain(true), WithCustomDomain(true))
	require.Error(t, e)
	var o GetConvergedAccessPointOutput
	require.NoError(t, json.NewDecoder(bytes.NewBufferString(`{"Name":"legacy","Status":"READY"}`)).Decode(&o))
	require.Nil(t, o.Failure)
}

func TestBucketCAPEndpointSchemes(t *testing.T) {
	cases := []struct {
		endpoint, scheme, host, path string
		capMode                      bool
	}{
		{"http://{bucket}-bucket-cap.example.com", "http", "photos-bucket-cap.example.com", "/file", true},
		{"https://{bucket}-bucket-cap.example.com", "https", "photos-bucket-cap.example.com", "/file", true},
		{"{bucket}-bucket-cap.example.com", "https", "photos-bucket-cap.example.com", "/file", true},
		{"http://192.0.2.1", "http", "192.0.2.1", "/photos/file", false},
	}
	for _, tc := range cases {
		t.Run(tc.endpoint, func(t *testing.T) {
			c, err := NewClientV2(tc.endpoint, WithRegion("cn-beijing"), WithBucketCAPDomain(tc.capMode),
				WithCredentials(NewStaticCredentials(capTestFixture("ak"), capTestFixture("sk"))),
				WithHTTPTransport(requestRoundTripperFunc(func(r *http.Request) (*http.Response, error) {
					require.Equal(t, tc.scheme, r.URL.Scheme)
					require.Equal(t, tc.host, r.URL.Host)
					require.Equal(t, tc.path, r.URL.Path)
					return capTestResponse(r, 200, ""), nil
				})))
			require.NoError(t, err)
			defer c.Close()
			_, err = c.HeadObjectV2(context.Background(), &HeadObjectV2Input{Bucket: "photos", Key: "file"})
			require.NoError(t, err)
		})
	}
}

func TestBucketCAPResumableCopySharedCAP(t *testing.T) {
	var hosts, methods []string
	c, e := NewClientV2("https://{bucket}-bucket-cap-one.example.com", WithRegion("cn-beijing"), WithCredentials(NewStaticCredentials(capTestFixture("ak"), capTestFixture("sk"))), WithBucketCAPDomain(true), WithHTTPTransport(requestRoundTripperFunc(func(r *http.Request) (*http.Response, error) {
		hosts = append(hosts, r.URL.Host)
		methods = append(methods, r.Method)
		if r.Method == "HEAD" {
			res := capTestResponse(r, 200, "")
			res.Header.Set("Content-Length", "3")
			res.Header.Set("ETag", `"source-etag"`)
			return res, nil
		}
		_, uploads := r.URL.Query()["uploads"]
		if r.Method == "POST" && uploads {
			return capTestResponse(r, 200, `{"UploadId":"upload-1"}`), nil
		}
		if r.Method == "PUT" {
			require.Contains(t, r.Header.Get("X-Tos-Copy-Source"), "source-bucket/source.txt")
			return capTestResponse(r, 200, `{"ETag":"part-etag","LastModified":"2026-11-05T00:00:00Z"}`), nil
		}
		return capTestResponse(r, 200, `{"ETag":"final-etag","Bucket":"target-bucket","Key":"target.txt"}`), nil
	})))
	require.NoError(t, e)
	defer c.Close()
	_, e = c.ResumableCopyObject(context.Background(), &ResumableCopyObjectInput{CreateMultipartUploadV2Input: CreateMultipartUploadV2Input{Bucket: "target-bucket", Key: "target.txt"}, SrcBucket: "source-bucket", SrcKey: "source.txt", TaskNum: 1, PartSize: 5 * 1024 * 1024})
	require.NoError(t, e)
	require.Equal(t, []string{"HEAD", "POST", "PUT", "POST"}, methods)
	require.Equal(t, "source-bucket-bucket-cap-one.example.com", hosts[0])
	for _, host := range hosts[1:] {
		require.Equal(t, "target-bucket-bucket-cap-one.example.com", host)
	}
}
