package tos

import (
	"bytes"
	"context"
	"net/http"
)

// TLSConfig specifies the range of TLS versions allowed for a bucket.
type TLSConfig struct {
	Enable bool `json:"Enable"`
	// MinTLSVersion and MaxTLSVersion are required when Enable is true.
	MinTLSVersion string `json:"MinTLSVersion,omitempty"`
	MaxTLSVersion string `json:"MaxTLSVersion,omitempty"`
}

type PutBucketHttpsConfigInput struct {
	Bucket       string    `json:"-"`
	TLS          TLSConfig `json:"TLS"`
	GenericInput `json:"-"`
}

type PutBucketHttpsConfigOutput struct {
	RequestInfo
}

type GetBucketHttpsConfigInput struct {
	Bucket string
	GenericInput
}

type GetBucketHttpsConfigOutput struct {
	RequestInfo
	TLS TLSConfig `json:"TLS"`
}

// PutBucketHttpsConfig configures the TLS version range for a bucket.
func (cli *ClientV2) PutBucketHttpsConfig(ctx context.Context, input *PutBucketHttpsConfigInput) (*PutBucketHttpsConfigOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}
	if input.TLS.Enable && (input.TLS.MinTLSVersion == "" || input.TLS.MaxTLSVersion == "") {
		return nil, newTosClientError("tos: MinTLSVersion and MaxTLSVersion are required when TLS version settings are enabled", nil)
	}

	data, contentMD5, err := marshalInput("PutBucketHttpsConfig", input)
	if err != nil {
		return nil, err
	}
	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("httpsConfig", "").
		WithHeader(HeaderContentMD5, contentMD5).
		WithRetry(OnRetryFromStart, StatusCodeClassifier{}).
		Request(ctx, http.MethodPut, bytes.NewReader(data), cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()
	return &PutBucketHttpsConfigOutput{RequestInfo: res.RequestInfo()}, nil
}

// GetBucketHttpsConfig retrieves the TLS version settings for a bucket.
func (cli *ClientV2) GetBucketHttpsConfig(ctx context.Context, input *GetBucketHttpsConfigInput) (*GetBucketHttpsConfigOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}
	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("httpsConfig", "").
		WithRetry(nil, StatusCodeClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()
	output := GetBucketHttpsConfigOutput{RequestInfo: res.RequestInfo()}
	if err := marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}
