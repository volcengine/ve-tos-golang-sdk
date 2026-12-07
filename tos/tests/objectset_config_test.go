package tests

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/volcengine/ve-tos-golang-sdk/v2/tos"
	"github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

// objectSetFixture 保存本轮测试创建的集合与唯一标签；桶级标签用例串行执行。
type objectSetFixture struct {
	client *tos.ClientV2
	bucket string
	name   string
	tag    tos.Tag
}

// TestObjectSetBOE 使用已启用 ObjectSet 的 BOE 测试桶验证 SDK 的实际读写行为。
func TestObjectSetBOE(t *testing.T) {
	ctx := context.Background()
	env := newTestEnv(t)
	// 1. 从集成测试环境读取桶和凭据，使用 SDK 的 HTTPS 传输。
	if env.region != "cn-boe" || env.endpoint == "" || env.testBucketName == "" || env.accessKey == "" || env.secretKey == "" {
		t.Skip("需要 BOE 测试环境：TOS_GO_SDK_REGION、ENDPOINT、TEST_BUCKET_NAME、AK 和 SK（均使用 TOS_GO_SDK_ 前缀）")
	}
	client := env.prepareClient("", tos.WithEnableVerifySSL(true), tos.WithLogger(nil), tos.WithFollowRedirectTimes(0))
	bucket := env.testBucketName
	cfg, err := client.GetBucketObjectSetConfiguration(ctx, &tos.GetBucketObjectSetConfigurationInput{Bucket: bucket})
	checkSuccess(t, cfg, err, http.StatusOK)
	require.Positive(t, cfg.PathLevel)
	require.NotEmpty(t, cfg.CustomDelimiter)

	// 2. 按桶的层级和分隔符创建唯一集合，所有子测试结束后删除。
	setPrefix := "sdk-test-" + randomString(16)
	f := objectSetFixture{client: client, bucket: bucket, tag: tos.Tag{Key: "sdk-test", Value: setPrefix},
		name: setPrefix + cfg.CustomDelimiter + strings.Repeat("v"+cfg.CustomDelimiter, cfg.PathLevel-1)}
	put, err := client.PutObjectSet(ctx, &tos.PutObjectSetInput{Bucket: bucket, ObjectSetName: f.name, TagSet: tos.TagSet{Tags: []tos.Tag{f.tag}}})
	checkSuccess(t, put, err, http.StatusOK)
	defer func() {
		del, err := client.DeleteObjectSet(ctx, &tos.DeleteObjectSetInput{Bucket: bucket, ObjectSetName: f.name})
		checkSuccess(t, del, err, http.StatusNoContent)
	}()

	// 3. 从详情与列表比对同一集合；列表中的统计属性由服务端选择是否返回。
	t.Run("ReadFields", func(t *testing.T) {
		detail, err := client.GetObjectSet(ctx, &tos.GetObjectSetInput{Bucket: bucket, ObjectSetName: f.name})
		checkSuccess(t, detail, err, http.StatusOK)
		require.Positive(t, detail.ObjectSetID)
		require.NotNil(t, detail.Properties)
		require.Equal(t, []tos.Tag{f.tag}, detail.TagSet.Tags)
		page, err := client.ListObjectSet(ctx, &tos.ListObjectSetInput{Bucket: bucket, Prefix: setPrefix, MaxKeys: 2})
		checkSuccess(t, page, err, http.StatusOK)
		require.Len(t, page.ObjectSets, 1)
		require.Equal(t, f.name, page.ObjectSets[0].ObjectSetName)
		require.Equal(t, detail.ObjectSetID, page.ObjectSets[0].ObjectSetID)
		if page.ObjectSets[0].Properties != nil {
			require.Equal(t, detail.Properties, page.ObjectSets[0].Properties)
		}
	})

	// 4. 分别验证两个配置作用域及各自的生命周期读写入口。
	t.Run("ConfigBySet", func(t *testing.T) { f.configBySet(ctx, t) })
	t.Run("ConfigByTag", func(t *testing.T) { f.configByTag(ctx, t) })
	t.Run("LifecycleBySet", func(t *testing.T) { f.lifecycle(ctx, t, false) })
	t.Run("LifecycleByTag", func(t *testing.T) { f.lifecycle(ctx, t, true) })
}

// requireObjectSetServiceError 检查真实服务端的状态码、业务错误和请求标识。
func requireObjectSetServiceError(t *testing.T, err error, status int, code string) *tos.TosServerError {
	t.Helper()
	var serverErr *tos.TosServerError
	require.ErrorAs(t, err, &serverErr)
	require.Equal(t, status, serverErr.StatusCode)
	require.Equal(t, code, serverErr.Code)
	require.NotEmpty(t, serverErr.RequestID)
	return serverErr
}

// configBySet 验证集合配置的增量更新、读取和删除。
func (f objectSetFixture) configBySet(ctx context.Context, t *testing.T) {
	// 1. 先写存储类型，写入成功后为失败路径也登记清理。
	cfg := tos.ObjectSetConfig{StorageClass: tos.ObjectSetStorageClassConfig{StorageClass: enum.StorageClassIa}}
	put, err := f.client.PutObjectSetConfigBySet(ctx, &tos.PutObjectSetConfigBySetInput{Bucket: f.bucket, ObjectSetName: f.name, Config: cfg})
	checkSuccess(t, put, err, http.StatusOK)
	get := &tos.GetObjectSetConfigBySetInput{Bucket: f.bucket, ObjectSetName: f.name}
	defer func() {
		del, err := f.client.DeleteObjectSetConfigBySet(ctx, &tos.DeleteObjectSetConfigBySetInput{Bucket: f.bucket, ObjectSetName: f.name})
		checkSuccess(t, del, err, http.StatusNoContent)
		_, err = f.client.GetObjectSetConfigBySet(ctx, get)
		requireObjectSetServiceError(t, err, http.StatusNotFound, "ObjectSetConfigNotExist")
	}()

	// 2. BySet 按子配置合并；只写加密，验证非默认存储类型 IA 仍保留。
	cfg.Encryption = tos.ObjectSetEncryptionConfig{SSEAlgorithm: "AES256"}
	put, err = f.client.PutObjectSetConfigBySet(ctx, &tos.PutObjectSetConfigBySetInput{Bucket: f.bucket, ObjectSetName: f.name,
		Config: tos.ObjectSetConfig{Encryption: cfg.Encryption}})
	checkSuccess(t, put, err, http.StatusOK)
	out, err := f.client.GetObjectSetConfigBySet(ctx, get)
	checkSuccess(t, out, err, http.StatusOK)
	require.Equal(t, cfg.StorageClass, out.Config.StorageClass)
	require.Equal(t, cfg.Encryption, out.Config.Encryption)
}

// configByTag 验证标签配置的读写删除；仅在桶内无既有标签规则时写入。
func (f objectSetFixture) configByTag(ctx context.Context, t *testing.T) {
	// 1. 标签配置作用于整桶，只在确认配置不存在时开始。
	get := &tos.GetObjectSetConfigByTagInput{Bucket: f.bucket}
	_, err := f.client.GetObjectSetConfigByTag(ctx, get)
	requireObjectSetServiceError(t, err, http.StatusNotFound, "ObjectSetConfigNotExist")

	// 2. 使用唯一标签写入两项配置，并验证服务端返回的规则。
	cfg := tos.ObjectSetConfig{Encryption: tos.ObjectSetEncryptionConfig{SSEAlgorithm: "AES256"},
		StorageClass: tos.ObjectSetStorageClassConfig{StorageClass: enum.StorageClassStandard}}
	rules := []tos.ObjectSetConfigRule{{Tag: f.tag, Config: cfg}}
	put, err := f.client.PutObjectSetConfigByTag(ctx, &tos.PutObjectSetConfigByTagInput{Bucket: f.bucket, Rules: rules})
	checkSuccess(t, put, err, http.StatusOK)
	defer func() {
		// 3. 删除前再次核对规则归属，删除后确认服务端返回配置不存在。
		out, err := f.client.GetObjectSetConfigByTag(ctx, get)
		checkSuccess(t, out, err, http.StatusOK)
		require.Len(t, out.Rules, 1)
		require.Equal(t, f.tag, out.Rules[0].Tag)
		del, err := f.client.DeleteObjectSetConfigByTag(ctx, &tos.DeleteObjectSetConfigByTagInput{Bucket: f.bucket})
		checkSuccess(t, del, err, http.StatusNoContent)
		_, err = f.client.GetObjectSetConfigByTag(ctx, get)
		requireObjectSetServiceError(t, err, http.StatusNotFound, "ObjectSetConfigNotExist")
	}()
	out, err := f.client.GetObjectSetConfigByTag(ctx, get)
	checkSuccess(t, out, err, http.StatusOK)
	require.Len(t, out.Rules, 1)
	require.Equal(t, f.tag, out.Rules[0].Tag)
	require.Equal(t, cfg.StorageClass, out.Rules[0].Config.StorageClass)
	require.Equal(t, cfg.Encryption, out.Rules[0].Config.Encryption)
}
