package tos

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"strconv"
)

type capRequestOptions struct {
	account, name, suffix, method string
	body                          interface{}
	query                         url.Values
	generic                       GenericInput
	output                        interface{}
	expected                      int
}

func validateCAPName(name string) error {
	if len(name) < 3 || len(name) > 50 || name[0] == '-' || name[len(name)-1] == '-' {
		return newTosClientError("invalid CAP name", nil)
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return newTosClientError("invalid CAP name", nil)
		}
	}
	return nil
}

func capControlPath(name, suffix string) (string, error) {
	path := "/caps"
	if name == "" {
		return path + suffix, nil
	}
	if err := validateCAPName(name); err != nil {
		return "", err
	}
	return path + "/" + name + suffix, nil
}

func (cli *ClientV2) closeCAPResponse(res *Response) {
	if err := res.Close(); err != nil && cli.logger != nil {
		cli.logger.Warn("failed to close CAP response: ", err)
	}
}

func (cli *ClientV2) capRequest(ctx context.Context, options capRequestOptions) (RequestInfo, error) {
	if options.account == "" {
		return RequestInfo{}, newTosClientError("account id cannot be empty", nil)
	}
	if err := IsValidAccountID(options.account); err != nil {
		return RequestInfo{}, err
	}
	path, err := capControlPath(options.name, options.suffix)
	if err != nil {
		return RequestInfo{}, err
	}
	var data []byte
	var md5 string
	if options.body != nil {
		data, md5, err = marshalInput("ConvergedAccessPoint", options.body)
		if err != nil {
			return RequestInfo{}, err
		}
	}
	builder := cli.newControlBuilder(options.account).SetGeneric(options.generic).WithRetry(OnRetryFromStart, StatusCodeClassifier{})
	if options.body != nil {
		builder.WithHeader(HeaderContentType, "application/json").WithHeader(HeaderContentMD5, md5)
	}
	for k, values := range options.query {
		for _, v := range values {
			builder.WithQuery(k, v)
		}
	}
	res, err := builder.RequestControl(ctx, options.method, bytes.NewReader(data), path, cli.roundTripper(options.expected))
	if err != nil {
		return RequestInfo{}, err
	}
	defer cli.closeCAPResponse(res)
	info := res.RequestInfo()
	if options.output != nil {
		err = marshalOutput(res, options.output)
	}
	return info, err
}

// CreateConvergedAccessPoint calls the CAP control-plane API. Configuration writes complete asynchronously.
func (cli *ClientV2) CreateConvergedAccessPoint(ctx context.Context, input *CreateConvergedAccessPointInput) (*CreateConvergedAccessPointOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := validateCAPName(input.Name); err != nil {
		return nil, err
	}
	query := make(url.Values)
	output := &CreateConvergedAccessPointOutput{}
	info, err := cli.capRequest(ctx, capRequestOptions{
		account:  input.AccountID,
		name:     "",
		suffix:   "",
		method:   http.MethodPut,
		body:     input,
		query:    query,
		generic:  input.GenericInput,
		output:   output,
		expected: http.StatusOK,
	})
	if err != nil {
		return nil, err
	}
	output.RequestInfo = info
	return output, nil
}

// GetConvergedAccessPoint calls the CAP control-plane API. Configuration writes complete asynchronously.
func (cli *ClientV2) GetConvergedAccessPoint(ctx context.Context, input *GetConvergedAccessPointInput) (*GetConvergedAccessPointOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if input.Name == "" {
		return nil, newTosClientError("CAP name cannot be empty", nil)
	}
	query := make(url.Values)
	output := &GetConvergedAccessPointOutput{}
	info, err := cli.capRequest(ctx, capRequestOptions{
		account:  input.AccountID,
		name:     input.Name,
		suffix:   "",
		method:   http.MethodGet,
		body:     nil,
		query:    query,
		generic:  input.GenericInput,
		output:   output,
		expected: http.StatusOK,
	})
	if err != nil {
		return nil, err
	}
	output.RequestInfo = info
	return output, nil
}

// ListConvergedAccessPoints calls the CAP control-plane API. Configuration writes complete asynchronously.
func (cli *ClientV2) ListConvergedAccessPoints(ctx context.Context, input *ListConvergedAccessPointsInput) (*ListConvergedAccessPointsOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	query := make(url.Values)
	if input.MaxResult < 0 || input.MaxResult > 1000 {
		return nil, newTosClientError("maxResult must be 1 to 1000", nil)
	}
	if input.MaxResult != 0 {
		query.Set("maxResult", strconv.Itoa(input.MaxResult))
	}
	if input.NextToken != "" {
		query.Set("nextToken", input.NextToken)
	}
	output := &ListConvergedAccessPointsOutput{}
	info, err := cli.capRequest(ctx, capRequestOptions{
		account:  input.AccountID,
		name:     "",
		suffix:   "",
		method:   http.MethodGet,
		body:     nil,
		query:    query,
		generic:  input.GenericInput,
		output:   output,
		expected: http.StatusOK,
	})
	if err != nil {
		return nil, err
	}
	output.RequestInfo = info
	return output, nil
}

// DeleteConvergedAccessPoint calls the CAP control-plane API. Configuration writes complete asynchronously.
func (cli *ClientV2) DeleteConvergedAccessPoint(ctx context.Context, input *DeleteConvergedAccessPointInput) (*DeleteConvergedAccessPointOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if input.Name == "" {
		return nil, newTosClientError("CAP name cannot be empty", nil)
	}
	query := make(url.Values)
	output := &DeleteConvergedAccessPointOutput{}
	info, err := cli.capRequest(ctx, capRequestOptions{
		account:  input.AccountID,
		name:     input.Name,
		suffix:   "",
		method:   http.MethodDelete,
		body:     nil,
		query:    query,
		generic:  input.GenericInput,
		output:   nil,
		expected: http.StatusNoContent,
	})
	if err != nil {
		return nil, err
	}
	output.RequestInfo = info
	return output, nil
}

// PutConvergedAccessPointIPRule calls the CAP control-plane API. Configuration writes complete asynchronously.
func (cli *ClientV2) PutConvergedAccessPointIPRule(ctx context.Context, input *PutConvergedAccessPointIPRuleInput) (*PutConvergedAccessPointIPRuleOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if input.Name == "" {
		return nil, newTosClientError("CAP name cannot be empty", nil)
	}
	query := make(url.Values)
	output := &PutConvergedAccessPointIPRuleOutput{}
	info, err := cli.capRequest(ctx, capRequestOptions{
		account:  input.AccountID,
		name:     input.Name,
		suffix:   "/ip-rules",
		method:   http.MethodPut,
		body:     input,
		query:    query,
		generic:  input.GenericInput,
		output:   nil,
		expected: http.StatusOK,
	})
	if err != nil {
		return nil, err
	}
	output.RequestInfo = info
	return output, nil
}

// PutConvergedAccessPointResource calls the CAP control-plane API. Configuration writes complete asynchronously.
func (cli *ClientV2) PutConvergedAccessPointResource(ctx context.Context, input *PutConvergedAccessPointResourceInput) (*PutConvergedAccessPointResourceOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if input.Name == "" {
		return nil, newTosClientError("CAP name cannot be empty", nil)
	}
	query := make(url.Values)
	output := &PutConvergedAccessPointResourceOutput{}
	info, err := cli.capRequest(ctx, capRequestOptions{
		account:  input.AccountID,
		name:     input.Name,
		suffix:   "/resources",
		method:   http.MethodPut,
		body:     input,
		query:    query,
		generic:  input.GenericInput,
		output:   nil,
		expected: http.StatusOK,
	})
	if err != nil {
		return nil, err
	}
	output.RequestInfo = info
	return output, nil
}

// PutConvergedAccessPointDomainResolution calls the CAP control-plane API. Configuration writes complete asynchronously.
func (cli *ClientV2) PutConvergedAccessPointDomainResolution(ctx context.Context, input *PutConvergedAccessPointDomainResolutionInput) (*PutConvergedAccessPointDomainResolutionOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if input.Name == "" {
		return nil, newTosClientError("CAP name cannot be empty", nil)
	}
	query := make(url.Values)
	output := &PutConvergedAccessPointDomainResolutionOutput{}
	info, err := cli.capRequest(ctx, capRequestOptions{
		account:  input.AccountID,
		name:     input.Name,
		suffix:   "/domain-resolutions",
		method:   http.MethodPut,
		body:     input,
		query:    query,
		generic:  input.GenericInput,
		output:   nil,
		expected: http.StatusOK,
	})
	if err != nil {
		return nil, err
	}
	output.RequestInfo = info
	return output, nil
}

// PutConvergedAccessPointObjectSet calls the CAP control-plane API. Configuration writes complete asynchronously.
func (cli *ClientV2) PutConvergedAccessPointObjectSet(ctx context.Context, input *PutConvergedAccessPointObjectSetInput) (*PutConvergedAccessPointObjectSetOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if input.Name == "" {
		return nil, newTosClientError("CAP name cannot be empty", nil)
	}
	query := make(url.Values)
	output := &PutConvergedAccessPointObjectSetOutput{}
	info, err := cli.capRequest(ctx, capRequestOptions{
		account:  input.AccountID,
		name:     input.Name,
		suffix:   "/object-sets",
		method:   http.MethodPut,
		body:     input,
		query:    query,
		generic:  input.GenericInput,
		output:   nil,
		expected: http.StatusOK,
	})
	if err != nil {
		return nil, err
	}
	output.RequestInfo = info
	return output, nil
}

// PutConvergedAccessPointCustomEndpoint calls the CAP control-plane API. Configuration writes complete asynchronously.
func (cli *ClientV2) PutConvergedAccessPointCustomEndpoint(ctx context.Context, input *PutConvergedAccessPointCustomEndpointInput) (*PutConvergedAccessPointCustomEndpointOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if input.Name == "" {
		return nil, newTosClientError("CAP name cannot be empty", nil)
	}
	query := make(url.Values)
	output := &PutConvergedAccessPointCustomEndpointOutput{}
	info, err := cli.capRequest(ctx, capRequestOptions{
		account:  input.AccountID,
		name:     input.Name,
		suffix:   "/custom-endpoints",
		method:   http.MethodPut,
		body:     input,
		query:    query,
		generic:  input.GenericInput,
		output:   nil,
		expected: http.StatusOK,
	})
	if err != nil {
		return nil, err
	}
	output.RequestInfo = info
	return output, nil
}

// DeleteConvergedAccessPointCustomEndpoint calls the CAP control-plane API. Configuration writes complete asynchronously.
func (cli *ClientV2) DeleteConvergedAccessPointCustomEndpoint(ctx context.Context, input *DeleteConvergedAccessPointCustomEndpointInput) (*DeleteConvergedAccessPointCustomEndpointOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if input.Name == "" {
		return nil, newTosClientError("CAP name cannot be empty", nil)
	}
	query := make(url.Values)
	query.Set("domain", input.Domain)
	output := &DeleteConvergedAccessPointCustomEndpointOutput{}
	info, err := cli.capRequest(ctx, capRequestOptions{
		account:  input.AccountID,
		name:     input.Name,
		suffix:   "/custom-endpoints",
		method:   http.MethodDelete,
		body:     nil,
		query:    query,
		generic:  input.GenericInput,
		output:   nil,
		expected: http.StatusNoContent,
	})
	if err != nil {
		return nil, err
	}
	output.RequestInfo = info
	return output, nil
}

// ListConvergedAccessPointCustomEndpointCaps calls the CAP control-plane API. Configuration writes complete asynchronously.
func (cli *ClientV2) ListConvergedAccessPointCustomEndpointCaps(ctx context.Context, input *ListConvergedAccessPointCustomEndpointCapsInput) (*ListConvergedAccessPointCustomEndpointCapsOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	query := make(url.Values)
	if input.MaxResult < 0 || input.MaxResult > 1000 {
		return nil, newTosClientError("maxResult must be 1 to 1000", nil)
	}
	if input.MaxResult != 0 {
		query.Set("maxResult", strconv.Itoa(input.MaxResult))
	}
	if input.NextToken != "" {
		query.Set("nextToken", input.NextToken)
	}
	query.Set("type", "custom-endpoints")
	output := &ListConvergedAccessPointCustomEndpointCapsOutput{}
	info, err := cli.capRequest(ctx, capRequestOptions{
		account:  input.AccountID,
		name:     "",
		suffix:   "",
		method:   http.MethodGet,
		body:     nil,
		query:    query,
		generic:  input.GenericInput,
		output:   output,
		expected: http.StatusOK,
	})
	if err != nil {
		return nil, err
	}
	output.RequestInfo = info
	return output, nil
}

// PutConvergedAccessPointCustomEndpointToken calls the CAP control-plane API. Configuration writes complete asynchronously.
func (cli *ClientV2) PutConvergedAccessPointCustomEndpointToken(ctx context.Context, input *PutConvergedAccessPointCustomEndpointTokenInput) (*PutConvergedAccessPointCustomEndpointTokenOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if input.Name == "" {
		return nil, newTosClientError("CAP name cannot be empty", nil)
	}
	query := make(url.Values)
	query.Set("token", "")
	output := &PutConvergedAccessPointCustomEndpointTokenOutput{}
	info, err := cli.capRequest(ctx, capRequestOptions{
		account:  input.AccountID,
		name:     input.Name,
		suffix:   "/custom-endpoints",
		method:   http.MethodPut,
		body:     input,
		query:    query,
		generic:  input.GenericInput,
		output:   output,
		expected: http.StatusOK,
	})
	if err != nil {
		return nil, err
	}
	output.RequestInfo = info
	return output, nil
}

// GetConvergedAccessPointCustomEndpointToken calls the CAP control-plane API. Configuration writes complete asynchronously.
func (cli *ClientV2) GetConvergedAccessPointCustomEndpointToken(ctx context.Context, input *GetConvergedAccessPointCustomEndpointTokenInput) (*GetConvergedAccessPointCustomEndpointTokenOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if input.Name == "" {
		return nil, newTosClientError("CAP name cannot be empty", nil)
	}
	query := make(url.Values)
	query.Set("token", "")
	query.Set("domain", input.Domain)
	output := &GetConvergedAccessPointCustomEndpointTokenOutput{}
	info, err := cli.capRequest(ctx, capRequestOptions{
		account:  input.AccountID,
		name:     input.Name,
		suffix:   "/custom-endpoints",
		method:   http.MethodGet,
		body:     nil,
		query:    query,
		generic:  input.GenericInput,
		output:   output,
		expected: http.StatusOK,
	})
	if err != nil {
		return nil, err
	}
	output.RequestInfo = info
	return output, nil
}
