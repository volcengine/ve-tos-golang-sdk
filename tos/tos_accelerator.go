package tos

import (
	"bytes"
	"context"
	"net/http"

	"github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

// TosAcceleratorCacheCapacity specifies RO cache capacity in GiB.
type TosAcceleratorCacheCapacity struct {
	Value int64 `json:"Value"`
}

// TosAcceleratorProvisionedBandwidth specifies RW provisioned bandwidth in MB/s.
type TosAcceleratorProvisionedBandwidth struct {
	Enable bool  `json:"Enable"`
	Value  int64 `json:"Value,omitempty"`
}

// TosAcceleratorCachePolicy selects objects through a single-region access point.
type TosAcceleratorCachePolicy struct {
	CachePath       string   `json:"CachePath"`
	IsSync          *bool    `json:"IsSync,omitempty"` // RO only; nil omits the field.
	IsPinned        bool     `json:"IsPinned"`
	TTL             *int64   `json:"TTL,omitempty"` // RW only; nil omits the field.
	ExcludePathList []string `json:"ExcludePathList,omitempty"`
}

// TosAccelerator is the public regional accelerator configuration.
type TosAccelerator struct {
	Name                 string                              `json:"Name,omitempty"`
	Region               string                              `json:"Region,omitempty"`
	AZ                   string                              `json:"AZ,omitempty"`
	Type                 enum.AcceleratorType                `json:"Type,omitempty"`
	CacheCapacity        *TosAcceleratorCacheCapacity        `json:"CacheCapacity,omitempty"`
	ProvisionedBandwidth *TosAcceleratorProvisionedBandwidth `json:"ProvisionedBandwidth,omitempty"`
	CachePolicy          []TosAcceleratorCachePolicy         `json:"CachePolicy,omitempty"`
}

type PutTosAcceleratorInput struct {
	GenericInput         `json:"-"`
	AccountID            string                              `json:"-"` // Required control-endpoint account; excluded from the configuration body.
	Name                 string                              `json:"Name"`
	Region               string                              `json:"Region"`
	AZ                   string                              `json:"AZ"`
	Type                 enum.AcceleratorType                `json:"Type,omitempty"`
	CacheCapacity        *TosAcceleratorCacheCapacity        `json:"CacheCapacity,omitempty"`
	ProvisionedBandwidth *TosAcceleratorProvisionedBandwidth `json:"ProvisionedBandwidth,omitempty"`
	CachePolicy          []TosAcceleratorCachePolicy         `json:"CachePolicy"`
	ProjectName          string                              `json:"-" location:"header" locationName:"X-Tos-Project-Name"`
}

type PutTosAcceleratorOutput struct {
	RequestInfo
}

type GetTosAcceleratorInput struct {
	GenericInput
	AccountID   string // Required control-endpoint account.
	Name        string // Empty lists all visible accelerators in the region.
	Verbose     bool   // True includes the verbose query flag; false omits it.
	ProjectName string `location:"header" locationName:"X-Tos-Project-Name"`
}

// GetTosAcceleratorOutput contains TosAccelerator for a named lookup, or
// Accelerators when Name is omitted. The regional API does not paginate.
type GetTosAcceleratorOutput struct {
	RequestInfo
	TosAccelerator
	Accelerators []TosAccelerator `json:"Accelerators,omitempty"`
}

type DeleteTosAcceleratorInput struct {
	GenericInput
	AccountID   string // Required control-endpoint account.
	Name        string
	ProjectName string `location:"header" locationName:"X-Tos-Project-Name"`
}

type DeleteTosAcceleratorOutput struct {
	RequestInfo
}

// PutTosAccelerator creates or completely replaces an accelerator's configuration
// through the control endpoint and submits SRAP binding. A failed request may have
// taken effect; query the configuration before retrying an outcome-unknown operation.
func (cli *ClientV2) PutTosAccelerator(ctx context.Context, input *PutTosAcceleratorInput) (*PutTosAcceleratorOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if input.AccountID == "" || input.Name == "" || input.Region == "" || input.AZ == "" || len(input.CachePolicy) == 0 {
		return nil, newTosClientError("account ID, name, region, AZ and cache policy must not be empty", nil)
	}
	data, contentMD5, err := marshalInput("PutTosAccelerator", input)
	if err != nil {
		return nil, err
	}
	res, err := cli.newControlBuilder(input.AccountID).
		SetGeneric(input.GenericInput).
		WithParams(*input).
		WithQuery("name", input.Name).
		WithHeader(HeaderContentType, "application/json").
		WithHeader(HeaderContentMD5, contentMD5).
		WithRetry(OnRetryFromStart, StatusCodeClassifier{}).
		RequestControl(ctx, http.MethodPut, bytes.NewReader(data), "/tosaccelerator", cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer cli.closeTosAcceleratorResponse(res)
	return &PutTosAcceleratorOutput{RequestInfo: res.RequestInfo()}, nil
}

// GetTosAccelerator uses the control endpoint to retrieve a named accelerator, or
// list regional accelerators when Name is empty. Verbose includes SRAP policies.
func (cli *ClientV2) GetTosAccelerator(ctx context.Context, input *GetTosAcceleratorInput) (*GetTosAcceleratorOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	rb := cli.newControlBuilder(input.AccountID).
		SetGeneric(input.GenericInput).
		WithParams(*input).
		WithRetry(nil, StatusCodeClassifier{})
	if input.Name != "" {
		rb.WithQuery("name", input.Name)
	}
	if input.Verbose {
		rb.WithQuery("verbose", "")
	}
	res, err := rb.RequestControl(ctx, http.MethodGet, nil, "/tosaccelerator", cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer cli.closeTosAcceleratorResponse(res)
	output := GetTosAcceleratorOutput{RequestInfo: res.RequestInfo()}
	if err := marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}

// DeleteTosAccelerator deletes an accelerator and submits its SRAP unbinding.
// Deleting an absent instance succeeds after the server checks permissions.
func (cli *ClientV2) DeleteTosAccelerator(ctx context.Context, input *DeleteTosAcceleratorInput) (*DeleteTosAcceleratorOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if input.AccountID == "" || input.Name == "" {
		return nil, newTosClientError("account ID and name must not be empty", nil)
	}
	res, err := cli.newControlBuilder(input.AccountID).
		SetGeneric(input.GenericInput).
		WithParams(*input).
		WithQuery("name", input.Name).
		WithRetry(nil, StatusCodeClassifier{}).
		RequestControl(ctx, http.MethodDelete, nil, "/tosaccelerator", cli.roundTripper(http.StatusNoContent))
	if err != nil {
		return nil, err
	}
	defer cli.closeTosAcceleratorResponse(res)
	return &DeleteTosAcceleratorOutput{RequestInfo: res.RequestInfo()}, nil
}

func (cli *ClientV2) closeTosAcceleratorResponse(res *Response) {
	if err := res.Close(); err != nil {
		logger := cli.logger
		if logger == nil {
			logger = stdlog
		}
		logger.Warn("tos: failed to close TosAccelerator response: ", err)
	}
}
