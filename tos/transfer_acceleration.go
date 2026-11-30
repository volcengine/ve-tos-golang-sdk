package tos

import (
	"bytes"
	"context"
	"net/http"

	"github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

// TransferAccelerationConfiguration describes whether bucket transfer acceleration is enabled.
type TransferAccelerationConfiguration struct {
	// Enabled is enum.TransferAccelerationEnabled or enum.TransferAccelerationDisabled.
	Enabled enum.TransferAccelerationStatusType `json:"Enabled"`
}

type PutBucketTransferAccelerationInput struct {
	Bucket                            string                            `json:"-"`
	TransferAccelerationConfiguration TransferAccelerationConfiguration `json:"TransferAccelerationConfiguration"`
	GenericInput                      `json:"-"`
}

type PutBucketTransferAccelerationOutput struct {
	RequestInfo
}

type GetBucketTransferAccelerationInput struct {
	Bucket string
	GenericInput
}

type GetBucketTransferAccelerationOutput struct {
	RequestInfo
	// Nil when the response does not include a transfer acceleration configuration.
	TransferAccelerationConfiguration *TransferAccelerationConfiguration `json:"TransferAccelerationConfiguration,omitempty"`
}

// PutBucketTransferAcceleration enables or disables transfer acceleration for a bucket.
func (cli *ClientV2) PutBucketTransferAcceleration(ctx context.Context, input *PutBucketTransferAccelerationInput) (*PutBucketTransferAccelerationOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}
	enabled := input.TransferAccelerationConfiguration.Enabled
	if enabled != enum.TransferAccelerationEnabled && enabled != enum.TransferAccelerationDisabled {
		return nil, newTosClientError("transfer acceleration Enabled must be \"true\" or \"false\"", nil)
	}

	data, contentMD5, err := marshalInput("PutBucketTransferAcceleration", input)
	if err != nil {
		return nil, err
	}
	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("transferAcceleration", "").
		WithHeader(HeaderContentMD5, contentMD5).
		WithRetry(OnRetryFromStart, StatusCodeClassifier{}).
		Request(ctx, http.MethodPut, bytes.NewReader(data), cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()
	return &PutBucketTransferAccelerationOutput{RequestInfo: res.RequestInfo()}, nil
}

// GetBucketTransferAcceleration retrieves the transfer acceleration configuration for a bucket.
func (cli *ClientV2) GetBucketTransferAcceleration(ctx context.Context, input *GetBucketTransferAccelerationInput) (*GetBucketTransferAccelerationOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}
	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("transferAcceleration", "").
		WithRetry(nil, StatusCodeClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()
	output := GetBucketTransferAccelerationOutput{RequestInfo: res.RequestInfo()}
	if err := marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}
