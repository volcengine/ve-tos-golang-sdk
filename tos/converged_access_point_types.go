package tos

// CAPResource describes the resources selected by a converged access point.
type CAPResource struct {
	Type    string              `json:"Type"`
	Buckets []CAPResourceBucket `json:"Buckets,omitempty"`
}
type CAPResourceBucket struct {
	Bucket          string `json:"Bucket"`
	BucketAccountID string `json:"BucketAccountId"`
	Region          string `json:"Region"`
}
type CAPIPRule struct {
	Type            string      `json:"Type"`
	VpcID           string      `json:"VpcId,omitempty"`
	SecurityGroupID string      `json:"SecurityGroupId,omitempty"`
	Subnets         []CAPSubnet `json:"Subnets,omitempty"`
}
type CAPSubnet struct {
	ZoneID   string `json:"ZoneId"`
	SubnetID string `json:"SubnetId"`
}
type CAPResolutionVpc struct {
	Region string `json:"Region"`
	VpcID  string `json:"VpcId"`
}
type CAPCustomEndpointRule struct {
	Domain   string `json:"Domain"`
	Protocol string `json:"Protocol,omitempty"`
	CertID   string `json:"CertId,omitempty"`
	RefCapID string `json:"RefCapId,omitempty"`
}
type CAPCustomEndpoint struct {
	CAPCustomEndpointRule
	Forbidden       bool         `json:"Forbidden,omitempty"`
	ForbiddenReason string       `json:"ForbiddenReason,omitempty"`
	CertStatus      string       `json:"CertStatus,omitempty"`
	Cname           string       `json:"Cname,omitempty"`
	BindCaps        []CAPBinding `json:"BindCaps,omitempty"`
}
type CAPBinding struct {
	ID   string `json:"Id"`
	Name string `json:"Name"`
}

// CAPDomainResolution is request configuration. Endpoint templates are read-only response fields.
type CAPDomainResolution struct {
	DomainType                    string                 `json:"DomainType"`
	Vpcs                          []CAPResolutionVpc     `json:"Vpcs,omitempty"`
	EnablePublicNetworkResolution bool                   `json:"EnablePublicNetworkResolution"`
	CustomEndpoint                *CAPCustomEndpointRule `json:"CustomEndpoint,omitempty"`
}
type CAPDomainResolutionInfo struct {
	DomainType                    string             `json:"DomainType"`
	Domain                        string             `json:"Domain,omitempty"`
	S3Domain                      string             `json:"S3Domain,omitempty"`
	BucketEndpointTemplate        string             `json:"BucketEndpointTemplate,omitempty"`
	S3BucketEndpointTemplate      string             `json:"S3BucketEndpointTemplate,omitempty"`
	Vpcs                          []CAPResolutionVpc `json:"Vpcs,omitempty"`
	EnablePublicNetworkResolution bool               `json:"EnablePublicNetworkResolution"`
	CustomEndpoint                *CAPCustomEndpoint `json:"CustomEndpoint,omitempty"`
}
type CAPObjectSetRule struct {
	Status string `json:"Status"`
}
type CAPFailure struct {
	Stage     string `json:"Stage"`
	Code      string `json:"Code"`
	Message   string `json:"Message"`
	Field     string `json:"Field,omitempty"`
	Retryable *bool  `json:"Retryable,omitempty"`
}
type ConvergedAccessPoint struct {
	Name             string                   `json:"Name"`
	ID               string                   `json:"Id"`
	NetPlane         string                   `json:"NetPlane"`
	Type             string                   `json:"Type,omitempty"`
	Scope            string                   `json:"Scope"`
	Status           string                   `json:"Status"`
	Available        bool                     `json:"Available"`
	IPRule           *CAPIPRule               `json:"IPRule,omitempty"`
	Resource         *CAPResource             `json:"Resource,omitempty"`
	DomainResolution *CAPDomainResolutionInfo `json:"DomainResolution,omitempty"`
	CustomEndpoint   *CAPCustomEndpoint       `json:"CustomEndpoint,omitempty"`
	ObjectSet        *CAPObjectSetRule        `json:"ObjectSet,omitempty"`
	CreateTime       int64                    `json:"CreateTime,omitempty"`
	UpdateTime       int64                    `json:"UpdateTime,omitempty"`
	Failure          *CAPFailure              `json:"Failure,omitempty"`
}
type CAPCustomDomainToken struct {
	Domain     string `json:"Domain"`
	Token      string `json:"Token"`
	ExpireTime int64  `json:"ExpireTime"`
	Verified   bool   `json:"Verified"`
}

type CreateConvergedAccessPointInput struct {
	AccountID    string `json:"-"`
	GenericInput `json:"-"`
	Name         string `json:"Name"`
	NetPlane     string `json:"NetPlane"`
}
type CreateConvergedAccessPointOutput struct {
	RequestInfo
	ConvergedAccessPoint
}

type GetConvergedAccessPointInput struct {
	AccountID    string `json:"-"`
	Name         string `json:"-"`
	GenericInput `json:"-"`
}
type GetConvergedAccessPointOutput struct {
	RequestInfo
	ConvergedAccessPoint
}

type ListConvergedAccessPointsInput struct {
	AccountID    string `json:"-"`
	GenericInput `json:"-"`
	MaxResult    int    `json:"-"`
	NextToken    string `json:"-"`
}
type ListConvergedAccessPointsOutput struct {
	RequestInfo
	ConvergedAccessPoints []ConvergedAccessPoint `json:"ConvergedAccessPoints"`
	NextToken             string                 `json:"NextToken"`
	IsTruncated           bool                   `json:"IsTruncated"`
}

type DeleteConvergedAccessPointInput struct {
	AccountID    string `json:"-"`
	Name         string `json:"-"`
	GenericInput `json:"-"`
}
type DeleteConvergedAccessPointOutput struct {
	RequestInfo
}

type PutConvergedAccessPointIPRuleInput struct {
	AccountID    string `json:"-"`
	Name         string `json:"-"`
	GenericInput `json:"-"`
	IPRule       CAPIPRule `json:"IPRule"`
}
type PutConvergedAccessPointIPRuleOutput struct {
	RequestInfo
}

type PutConvergedAccessPointResourceInput struct {
	AccountID    string `json:"-"`
	Name         string `json:"-"`
	GenericInput `json:"-"`
	ResourceType CAPResource `json:"ResourceType"`
}
type PutConvergedAccessPointResourceOutput struct {
	RequestInfo
}

type PutConvergedAccessPointDomainResolutionInput struct {
	AccountID        string `json:"-"`
	Name             string `json:"-"`
	GenericInput     `json:"-"`
	DomainResolution CAPDomainResolution `json:"DomainResolution"`
}
type PutConvergedAccessPointDomainResolutionOutput struct {
	RequestInfo
}

type PutConvergedAccessPointObjectSetInput struct {
	AccountID     string `json:"-"`
	Name          string `json:"-"`
	GenericInput  `json:"-"`
	ObjectSetRule CAPObjectSetRule `json:"ObjectSetRule"`
}
type PutConvergedAccessPointObjectSetOutput struct {
	RequestInfo
}

type PutConvergedAccessPointCustomEndpointInput struct {
	AccountID          string `json:"-"`
	Name               string `json:"-"`
	GenericInput       `json:"-"`
	CustomEndpointRule CAPCustomEndpointRule `json:"CustomEndpointRule"`
}
type PutConvergedAccessPointCustomEndpointOutput struct {
	RequestInfo
}

type DeleteConvergedAccessPointCustomEndpointInput struct {
	AccountID    string `json:"-"`
	Name         string `json:"-"`
	GenericInput `json:"-"`
	Domain       string `json:"-"`
}
type DeleteConvergedAccessPointCustomEndpointOutput struct {
	RequestInfo
}

type ListConvergedAccessPointCustomEndpointCapsInput struct {
	AccountID    string `json:"-"`
	GenericInput `json:"-"`
	MaxResult    int    `json:"-"`
	NextToken    string `json:"-"`
}
type ListConvergedAccessPointCustomEndpointCapsOutput struct {
	RequestInfo
	ConvergedAccessPoints []ConvergedAccessPoint `json:"ConvergedAccessPoints"`
	NextToken             string                 `json:"NextToken"`
	IsTruncated           bool                   `json:"IsTruncated"`
}

type PutConvergedAccessPointCustomEndpointTokenInput struct {
	AccountID          string `json:"-"`
	Name               string `json:"-"`
	GenericInput       `json:"-"`
	CustomEndpointRule CAPCustomEndpointRule `json:"CustomEndpointRule"`
}
type PutConvergedAccessPointCustomEndpointTokenOutput struct {
	RequestInfo
	CustomDomainToken CAPCustomDomainToken `json:"CustomDomainToken"`
}

type GetConvergedAccessPointCustomEndpointTokenInput struct {
	AccountID    string `json:"-"`
	Name         string `json:"-"`
	GenericInput `json:"-"`
	Domain       string `json:"-"`
}
type GetConvergedAccessPointCustomEndpointTokenOutput struct {
	RequestInfo
	CustomDomainToken CAPCustomDomainToken `json:"CustomDomainToken"`
}
