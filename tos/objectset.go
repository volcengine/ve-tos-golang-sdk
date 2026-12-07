package tos

import (
	"bytes"
	"context"
	"net/http"
	"strconv"

	"github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

// QosConfig defines QoS configuration for bucket ObjectSet.
type QosConfig struct {
	ReadsQps   int `json:"ReadsQps,omitempty"`
	WritesQps  int `json:"WritesQps,omitempty"`
	ListQps    int `json:"ListQps,omitempty"`
	ReadsRate  int `json:"ReadsRate,omitempty"`
	WritesRate int `json:"WritesRate,omitempty"`
}

// PutBucketObjectSetConfigurationInput is the input for PutBucketObjectSetConfiguration.
type PutBucketObjectSetConfigurationInput struct {
	Bucket                 string    `json:"-"`
	PathLevel              int       `json:"PathLevel"`
	CustomDelimiter        string    `json:"CustomDelimiter,omitempty"`
	EnableDefaultObjectSet bool      `json:"EnableDefaultObjectSet"`
	StorageQuota           string    `json:"StorageQuota,omitempty"`
	Qos                    QosConfig `json:"Qos,omitempty"`
	GenericInput           `json:"-"`
}

// PutBucketObjectSetConfigurationOutput is the output for PutBucketObjectSetConfiguration.
type PutBucketObjectSetConfigurationOutput struct {
	RequestInfo
}

// GetBucketObjectSetConfigurationInput is the input for GetBucketObjectSetConfiguration.
type GetBucketObjectSetConfigurationInput struct {
	Bucket       string `json:"-"`
	GenericInput `json:"-"`
}

// GetBucketObjectSetConfigurationOutput is the output for GetBucketObjectSetConfiguration.
type GetBucketObjectSetConfigurationOutput struct {
	RequestInfo
	PathLevel              int       `json:"PathLevel"`
	CustomDelimiter        string    `json:"CustomDelimiter"`
	EnableDefaultObjectSet bool      `json:"EnableDefaultObjectSet"`
	Qos                    QosConfig `json:"Qos"`
	StorageQuota           string    `json:"StorageQuota"`
}

// PutBucketObjectSetConfiguration sets ObjectSet configuration on a bucket.
func (cli *ClientV2) PutBucketObjectSetConfiguration(ctx context.Context,
	input *PutBucketObjectSetConfigurationInput) (*PutBucketObjectSetConfigurationOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	data, _, err := marshalInput("PutBucketObjectSetConfiguration", input)
	if err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectsetconfiguration", "").
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodPut, bytes.NewReader(data), cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := PutBucketObjectSetConfigurationOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

// GetBucketObjectSetConfiguration gets ObjectSet configuration of a bucket.
func (cli *ClientV2) GetBucketObjectSetConfiguration(ctx context.Context,
	input *GetBucketObjectSetConfigurationInput) (*GetBucketObjectSetConfigurationOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectsetconfiguration", "").
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := GetBucketObjectSetConfigurationOutput{RequestInfo: res.RequestInfo()}
	if err = marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}

// PutObjectSetQuotaByTag sets ObjectSet quota rules based on tags for a bucket.
func (cli *ClientV2) PutObjectSetQuotaByTag(ctx context.Context,
	input *PutObjectSetQuotaByTagInput) (*PutObjectSetQuotaByTagOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	data, _, err := marshalInput("PutObjectSetQuotaByTag", input)
	if err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectsetquotabytag", "").
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodPut, bytes.NewReader(data), cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := PutObjectSetQuotaByTagOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

// GetObjectSetQuotaByTag gets ObjectSet quota rules based on tags for a bucket.
func (cli *ClientV2) GetObjectSetQuotaByTag(ctx context.Context,
	input *GetObjectSetQuotaByTagInput) (*GetObjectSetQuotaByTagOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectsetquotabytag", "").
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := GetObjectSetQuotaByTagOutput{RequestInfo: res.RequestInfo()}
	if err = marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}

// DeleteObjectSetQuotaByTag deletes ObjectSet quota rules based on tags for a bucket.
func (cli *ClientV2) DeleteObjectSetQuotaByTag(ctx context.Context,
	input *DeleteObjectSetQuotaByTagInput) (*DeleteObjectSetQuotaByTagOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectsetquotabytag", "").
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodDelete, nil, cli.roundTripper(http.StatusNoContent))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := DeleteObjectSetQuotaByTagOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

// PutObjectSetQuota sets storage quota for a specified object set.
func (cli *ClientV2) PutObjectSetQuota(ctx context.Context, input *PutObjectSetQuotaInput) (*PutObjectSetQuotaOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	data, _, err := marshalInput("PutObjectSetQuota", input)
	if err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectsetquota", "").
		WithParams(*input).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodPut, bytes.NewReader(data), cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := PutObjectSetQuotaOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

// GetObjectSetQuota gets storage quota of a specified object set.
func (cli *ClientV2) GetObjectSetQuota(ctx context.Context, input *GetObjectSetQuotaInput) (*GetObjectSetQuotaOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectsetquota", "").
		WithParams(*input).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := GetObjectSetQuotaOutput{RequestInfo: res.RequestInfo()}
	if err = marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}

// GetObjectSetStorage gets storage usage statistics of a specified object set.
func (cli *ClientV2) GetObjectSetStorage(ctx context.Context, input *GetObjectSetStorageInput) (*GetObjectSetStorageOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectsetstorage", "").
		WithParams(*input).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := GetObjectSetStorageOutput{RequestInfo: res.RequestInfo()}
	if err = marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}

// PutObjectSetConfigBySet 按集合更新指定子配置，省略的子配置保留原值。
func (cli *ClientV2) PutObjectSetConfigBySet(ctx context.Context,
	input *PutObjectSetConfigBySetInput) (*PutObjectSetConfigBySetOutput, error) {
	// 1. 在构造请求前校验输入和桶名。
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}
	if err := validateObjectSetConfig(input.Config); err != nil {
		return nil, err
	}

	// 2. 用实际发送的 JSON 计算服务端校验的 Content-MD5。
	data, contentMD5, err := marshalInput("PutObjectSetConfigBySetInput", input)
	if err != nil {
		return nil, err
	}

	// 3. 通过桶端点发送请求，并校验该接口的成功状态码。
	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectSetConfigBySet", "").
		WithParams(*input).
		WithHeader(HeaderContentMD5, contentMD5).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodPut, bytes.NewReader(data), cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := PutObjectSetConfigBySetOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

// GetObjectSetConfigBySet 读取指定集合的配置。
func (cli *ClientV2) GetObjectSetConfigBySet(ctx context.Context,
	input *GetObjectSetConfigBySetInput) (*GetObjectSetConfigBySetOutput, error) {
	// 1. 在构造请求前校验输入和桶名。
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	// 2. 通过桶端点发送请求，并校验该接口的成功状态码。
	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectSetConfigBySet", "").
		WithParams(*input).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	// 3. 保留请求标识并解码配置正文。
	output := GetObjectSetConfigBySetOutput{RequestInfo: res.RequestInfo()}
	if err = marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}

// DeleteObjectSetConfigBySet 删除指定集合的整份配置。
func (cli *ClientV2) DeleteObjectSetConfigBySet(ctx context.Context,
	input *DeleteObjectSetConfigBySetInput) (*DeleteObjectSetConfigBySetOutput, error) {
	// 1. 在构造请求前校验输入和桶名。
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	// 2. 通过桶端点发送请求，并校验该接口的成功状态码。
	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectSetConfigBySet", "").
		WithParams(*input).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodDelete, nil, cli.roundTripper(http.StatusNoContent))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := DeleteObjectSetConfigBySetOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

// PutObjectSetConfigByTag 按标签更新匹配集合的子配置。
func (cli *ClientV2) PutObjectSetConfigByTag(ctx context.Context,
	input *PutObjectSetConfigByTagInput) (*PutObjectSetConfigByTagOutput, error) {
	// 1. 在构造请求前校验输入和桶名。
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}
	if err := validateObjectSetConfigRules(input.Rules); err != nil {
		return nil, err
	}

	// 2. 用实际发送的 JSON 计算服务端校验的 Content-MD5。
	data, contentMD5, err := marshalInput("PutObjectSetConfigByTagInput", input)
	if err != nil {
		return nil, err
	}

	// 3. 通过桶端点发送请求，并校验该接口的成功状态码。
	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectSetConfigByTag", "").
		WithHeader(HeaderContentMD5, contentMD5).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodPut, bytes.NewReader(data), cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := PutObjectSetConfigByTagOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

// GetObjectSetConfigByTag 读取桶内按标签配置的全部规则。
func (cli *ClientV2) GetObjectSetConfigByTag(ctx context.Context,
	input *GetObjectSetConfigByTagInput) (*GetObjectSetConfigByTagOutput, error) {
	// 1. 在构造请求前校验输入和桶名。
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	// 2. 通过桶端点发送请求，并校验该接口的成功状态码。
	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectSetConfigByTag", "").
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	// 3. 保留请求标识并解码配置正文。
	output := GetObjectSetConfigByTagOutput{RequestInfo: res.RequestInfo()}
	if err = marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}

// DeleteObjectSetConfigByTag 删除桶内全部按标签配置的规则。
func (cli *ClientV2) DeleteObjectSetConfigByTag(ctx context.Context,
	input *DeleteObjectSetConfigByTagInput) (*DeleteObjectSetConfigByTagOutput, error) {
	// 1. 在构造请求前校验输入和桶名。
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	// 2. 通过桶端点发送请求，并校验该接口的成功状态码。
	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectSetConfigByTag", "").
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodDelete, nil, cli.roundTripper(http.StatusNoContent))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := DeleteObjectSetConfigByTagOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

// validateObjectSetConfigRules 在发送前逐条检查规则中的存储类型。
func validateObjectSetConfigRules(rules []ObjectSetConfigRule) error {
	for _, rule := range rules {
		if err := validateObjectSetConfig(rule.Config); err != nil {
			return err
		}
	}
	return nil
}

// validateObjectSetConfig 校验集合支持的存储类型，允许仅配置加密或公开访问。
func validateObjectSetConfig(config ObjectSetConfig) error {
	// 空值表示省略存储配置；集合允许的存储类型由服务端单独定义。
	switch config.StorageClass.StorageClass {
	case "", enum.StorageClassStandard,
		enum.StorageClassIa,
		enum.StorageClassArchive,
		enum.StorageClassColdArchive,
		enum.StorageClassDeepColdArchive,
		enum.StorageClassIntelligentTiering:
		return nil
	default:
		return InvalidStorageClass
	}
}

// PutObjectSet creates or updates an object set with specified tags.
func (cli *ClientV2) PutObjectSet(ctx context.Context, input *PutObjectSetInput) (*PutObjectSetOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	data, _, err := marshalInput("PutObjectSetInput", input)
	if err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectset", "").
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodPut, bytes.NewReader(data), cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := PutObjectSetOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

// DeleteObjectSet deletes a specified object set.
func (cli *ClientV2) DeleteObjectSet(ctx context.Context, input *DeleteObjectSetInput) (*DeleteObjectSetOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectset", "").
		WithParams(*input).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodDelete, nil, cli.roundTripper(http.StatusNoContent))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := DeleteObjectSetOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

// ListObjectSet lists object sets in a bucket, with optional filtering.
func (cli *ClientV2) ListObjectSet(ctx context.Context, input *ListObjectSetInput) (*ListObjectSetOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectsets", "").
		WithParams(*input).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := ListObjectSetOutput{RequestInfo: res.RequestInfo()}
	if err = marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}

// GetObjectSet retrieves the tags of a specified object set.
func (cli *ClientV2) GetObjectSet(ctx context.Context, input *GetObjectSetInput) (*GetObjectSetOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectset", "").
		WithParams(*input).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := GetObjectSetOutput{RequestInfo: res.RequestInfo()}
	if err = marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}

// PutObjectSetTagging sets tags for a specified object set.
func (cli *ClientV2) PutObjectSetTagging(ctx context.Context,
	input *PutObjectSetTaggingInput) (*PutObjectSetTaggingOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	data, _, err := marshalInput("PutObjectSetTagging", input)
	if err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectsettagging", "").
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodPut, bytes.NewReader(data), cli.roundTripper(http.StatusNoContent))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := PutObjectSetTaggingOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

// GetObjectSetTagging retrieves tags of a specified object set.
func (cli *ClientV2) GetObjectSetTagging(ctx context.Context,
	input *GetObjectSetInput) (*GetObjectSetOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectsettagging", "").
		WithParams(*input).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := GetObjectSetOutput{RequestInfo: res.RequestInfo()}
	if err = marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}

// GetObjectSetEndpoint gets endpoints for a specified object set.
func (cli *ClientV2) GetObjectSetEndpoint(ctx context.Context,
	input *GetObjectSetEndpointInput) (*GetObjectSetEndpointOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectsetendpoint", "").
		WithParams(*input).
		WithRetry(OnRetryFromStart, ServerErrorClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := GetObjectSetEndpointOutput{RequestInfo: res.RequestInfo()}
	if err = marshalOutput(res, &output.Endpoints); err != nil {
		return nil, err
	}
	return &output, nil
}

const (
	objectSetAllowOverlapHeader   = "x-tos-allow-same-action-overlap"
	objectSetIDSTrashHeader       = "x-tos-ids-trash-rule-enable"
	objectSetLegacyIDSTrashHeader = "x-ids-trash-rule-enable"
	objectSetLegacyOverlapHeader  = "x-allow-same-action-overlap"
)

// withObjectSetLifecycleHeaders 在通用请求头基础上应用生命周期开关。
func (rb *requestBuilder) withObjectSetLifecycleHeaders(allowOverlap, idsTrash *bool) *requestBuilder {
	// 1. 显式指定时移除同义旧头，只让标准头参与签名和服务端判断。
	if allowOverlap != nil {
		rb.Header.Del(objectSetLegacyOverlapHeader)
		rb.WithHeader(objectSetAllowOverlapHeader, strconv.FormatBool(*allowOverlap))
	}
	// 2. 回收站开关独立覆盖其协议头，允许调用方显式关闭。
	if idsTrash != nil {
		rb.Header.Del(objectSetLegacyIDSTrashHeader)
		rb.WithHeader(objectSetIDSTrashHeader, strconv.FormatBool(*idsTrash))
	}
	return rb
}

// objectSetIDSTrashEnabled 优先读取公开协议头，并兼容仅返回旧头的服务端。
func objectSetIDSTrashEnabled(header http.Header) bool {
	// 1. 标准头的显式 false 同样有效，仅在缺省时读取旧头。
	if value := header.Get(objectSetIDSTrashHeader); value != "" {
		return value == "true"
	}
	return header.Get(objectSetLegacyIDSTrashHeader) == "true"
}

// PutObjectSetLifecycle sets or updates lifecycle rules for a specified object set.
func (cli *ClientV2) PutObjectSetLifecycle(ctx context.Context,
	input *PutObjectSetLifecycleInput) (*PutObjectSetLifecycleOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	data, contentMD5, err := marshalInput("PutObjectSetLifecycleInput", putBucketLifecycleInput{Rules: cli.parseLifecycleRules(input.Rules)})
	if err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectset-lifecycle", "").
		WithQuery("ObjectSetName", input.ObjectSetName).
		WithParams(*input).
		withObjectSetLifecycleHeaders(input.AllowSameActionOverlap, input.IDSTrashRuleEnable).
		WithHeader(HeaderContentMD5, contentMD5).
		WithRetry(OnRetryFromStart, StatusCodeClassifier{}).
		Request(ctx, http.MethodPut, bytes.NewReader(data), cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := PutObjectSetLifecycleOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

// GetObjectSetLifecycle gets lifecycle rules of a specified object set.
func (cli *ClientV2) GetObjectSetLifecycle(ctx context.Context,
	input *GetObjectSetLifecycleInput) (*GetObjectSetLifecycleOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectset-lifecycle", "").
		WithQuery("ObjectSetName", input.ObjectSetName).
		WithParams(*input).
		WithRetry(nil, StatusCodeClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	// 从响应头还原服务端生效的生命周期开关。
	output := GetObjectSetLifecycleOutput{
		RequestInfo:            res.RequestInfo(),
		AllowSameActionOverlap: res.Header.Get(objectSetAllowOverlapHeader) == "true",
		IDSTrashRuleEnable:     objectSetIDSTrashEnabled(res.Header),
	}
	if err = marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}

// DeleteObjectSetLifecycle deletes lifecycle rules of a specified object set.
func (cli *ClientV2) DeleteObjectSetLifecycle(ctx context.Context,
	input *DeleteObjectSetLifecycleInput) (*DeleteObjectSetLifecycleOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectset-lifecycle", "").
		WithQuery("ObjectSetName", input.ObjectSetName).
		WithParams(*input).
		WithRetry(nil, StatusCodeClassifier{}).
		Request(ctx, http.MethodDelete, nil, cli.roundTripper(http.StatusNoContent))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := DeleteObjectSetLifecycleOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

type putObjectSetLifecycleByTagInput struct {
	ObjectSetTagRules []objectSetLifecycleTagRule `json:"ObjectSetTagRules,omitempty"`
}

type objectSetLifecycleTagRule struct {
	Tag   Tag             `json:"Tag"`
	Rules []lifecycleRule `json:"Rules"`
}

// PutObjectSetLifecycleByTag sets or updates lifecycle rules based on object set tags.
func (cli *ClientV2) PutObjectSetLifecycleByTag(ctx context.Context,
	input *PutObjectSetLifecycleByTagInput) (*PutObjectSetLifecycleByTagOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	reqInput := putObjectSetLifecycleByTagInput{ObjectSetTagRules: make([]objectSetLifecycleTagRule, 0, len(input.ObjectSetTagRules))}
	for _, tagRule := range input.ObjectSetTagRules {
		reqInput.ObjectSetTagRules = append(reqInput.ObjectSetTagRules, objectSetLifecycleTagRule{
			Tag:   tagRule.Tag,
			Rules: cli.parseLifecycleRules(tagRule.Rules),
		})
	}

	data, contentMD5, err := marshalInput("PutObjectSetLifecycleByTagInput", reqInput)
	if err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectset-lifecycle-bytag", "").
		withObjectSetLifecycleHeaders(input.AllowSameActionOverlap, input.IDSTrashRuleEnable).
		WithHeader(HeaderContentMD5, contentMD5).
		WithRetry(OnRetryFromStart, StatusCodeClassifier{}).
		Request(ctx, http.MethodPut, bytes.NewReader(data), cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := PutObjectSetLifecycleByTagOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}

// GetObjectSetLifecycleByTag gets lifecycle rules based on object set tags.
func (cli *ClientV2) GetObjectSetLifecycleByTag(ctx context.Context,
	input *GetObjectSetLifecycleByTagInput) (*GetObjectSetLifecycleByTagOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectset-lifecycle-bytag", "").
		WithRetry(nil, StatusCodeClassifier{}).
		Request(ctx, http.MethodGet, nil, cli.roundTripper(http.StatusOK))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	// 从响应头还原服务端生效的生命周期开关。
	output := GetObjectSetLifecycleByTagOutput{
		RequestInfo:            res.RequestInfo(),
		AllowSameActionOverlap: res.Header.Get(objectSetAllowOverlapHeader) == "true",
		IDSTrashRuleEnable:     objectSetIDSTrashEnabled(res.Header),
	}
	if err = marshalOutput(res, &output); err != nil {
		return nil, err
	}
	return &output, nil
}

// DeleteObjectSetLifecycleByTag deletes lifecycle rules based on object set tags.
func (cli *ClientV2) DeleteObjectSetLifecycleByTag(ctx context.Context,
	input *DeleteObjectSetLifecycleByTagInput) (*DeleteObjectSetLifecycleByTagOutput, error) {
	if input == nil {
		return nil, InputIsNilClientError
	}
	if err := isValidBucketName(input.Bucket, cli.isCustomDomain); err != nil {
		return nil, err
	}

	res, err := cli.newBuilder(input.Bucket, "").
		SetGeneric(input.GenericInput).
		WithQuery("objectset-lifecycle-bytag", "").
		WithRetry(nil, StatusCodeClassifier{}).
		Request(ctx, http.MethodDelete, nil, cli.roundTripper(http.StatusNoContent))
	if err != nil {
		return nil, err
	}
	defer res.Close()

	output := DeleteObjectSetLifecycleByTagOutput{RequestInfo: res.RequestInfo()}
	return &output, nil
}
