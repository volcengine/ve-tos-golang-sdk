package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/volcengine/ve-tos-golang-sdk/v2/tos"
	"github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

func TestObjectSetLifecycle(t *testing.T) {
	var (
		env           = newTestEnv(t)
		bucket        = generateBucketName("objectset-lifecycle")
		cli           = env.prepareClient(bucket)
		ctx           = context.Background()
		objectSetName = "life/cycle/set"
	)
	defer func() {
		cleanBucket(t, cli, bucket)
	}()

	_, err := cli.PutBucketObjectSetConfiguration(ctx, &tos.PutBucketObjectSetConfigurationInput{
		Bucket:                 bucket,
		PathLevel:              3,
		CustomDelimiter:        "/",
		EnableDefaultObjectSet: true,
	})
	require.Nil(t, err)
	waitUntilObjectSetReady(t, bucket, cli)

	_, err = cli.PutObjectSet(ctx, &tos.PutObjectSetInput{
		Bucket:        bucket,
		ObjectSetName: objectSetName,
	})
	require.Nil(t, err)

	rule := tos.LifecycleRule{
		ID:     "rule1",
		Prefix: objectSetName + "/",
		Status: enum.LifecycleStatusEnabled,
		Expiration: &tos.Expiration{
			Days: 7,
		},
	}

	putOut, err := cli.PutObjectSetLifecycle(ctx, &tos.PutObjectSetLifecycleInput{
		Bucket:        bucket,
		ObjectSetName: objectSetName,
		Rules:         []tos.LifecycleRule{rule},
	})
	require.Nil(t, err)
	require.NotNil(t, putOut)
	require.Equal(t, http.StatusOK, putOut.StatusCode)

	getOut, err := cli.GetObjectSetLifecycle(ctx, &tos.GetObjectSetLifecycleInput{
		Bucket:        bucket,
		ObjectSetName: objectSetName,
	})
	require.Nil(t, err)
	require.NotNil(t, getOut)
	require.Equal(t, 1, len(getOut.Rules))
	require.Equal(t, rule, getOut.Rules[0])

	delOut, err := cli.DeleteObjectSetLifecycle(ctx, &tos.DeleteObjectSetLifecycleInput{
		Bucket:        bucket,
		ObjectSetName: objectSetName,
	})
	require.Nil(t, err)
	require.NotNil(t, delOut)
	require.Equal(t, http.StatusNoContent, delOut.StatusCode)

	getOut, err = cli.GetObjectSetLifecycle(ctx, &tos.GetObjectSetLifecycleInput{
		Bucket:        bucket,
		ObjectSetName: objectSetName,
	})
	require.NotNil(t, err)
	require.Nil(t, getOut)
	require.Equal(t, http.StatusNotFound, tos.StatusCode(err))
}

func TestObjectSetLifecycleByTag(t *testing.T) {
	var (
		env    = newTestEnv(t)
		bucket = generateBucketName("objectset-lifecycle-bytag")
		cli    = env.prepareClient(bucket)
		ctx    = context.Background()
	)
	defer func() {
		cleanBucket(t, cli, bucket)
	}()

	_, err := cli.PutBucketObjectSetConfiguration(ctx, &tos.PutBucketObjectSetConfigurationInput{
		Bucket:                 bucket,
		PathLevel:              3,
		CustomDelimiter:        "/",
		EnableDefaultObjectSet: true,
	})
	require.Nil(t, err)
	waitUntilObjectSetReady(t, bucket, cli)

	_, err = cli.PutObjectSet(ctx, &tos.PutObjectSetInput{
		Bucket:        bucket,
		ObjectSetName: "tag/a/b",
		TagSet:        tos.TagSet{Tags: []tos.Tag{{Key: "key1", Value: "value1"}}},
	})
	require.Nil(t, err)

	tagRule := tos.ObjectSetTagLifecycleRule{
		Tag: tos.Tag{Key: "key1", Value: "value1"},
		Rules: []tos.LifecycleRule{{
			ID:     "rule1",
			Prefix: "prefix",
			Status: enum.LifecycleStatusEnabled,
			Expiration: &tos.Expiration{
				Days: 1,
			},
		}},
	}

	putOut, err := cli.PutObjectSetLifecycleByTag(ctx, &tos.PutObjectSetLifecycleByTagInput{
		Bucket:            bucket,
		ObjectSetTagRules: []tos.ObjectSetTagLifecycleRule{tagRule},
	})
	require.Nil(t, err)
	require.NotNil(t, putOut)
	require.Equal(t, http.StatusOK, putOut.StatusCode)

	getOut, err := cli.GetObjectSetLifecycleByTag(ctx, &tos.GetObjectSetLifecycleByTagInput{Bucket: bucket})
	require.Nil(t, err)
	require.NotNil(t, getOut)
	require.Equal(t, 1, len(getOut.ObjectSetTagRules))
	require.Equal(t, tagRule, getOut.ObjectSetTagRules[0])

	delOut, err := cli.DeleteObjectSetLifecycleByTag(ctx, &tos.DeleteObjectSetLifecycleByTagInput{Bucket: bucket})
	require.Nil(t, err)
	require.NotNil(t, delOut)
	require.Equal(t, http.StatusNoContent, delOut.StatusCode)

	getOut, err = cli.GetObjectSetLifecycleByTag(ctx, &tos.GetObjectSetLifecycleByTagInput{Bucket: bucket})
	require.NotNil(t, err)
	require.Nil(t, getOut)
	require.Equal(t, http.StatusNotFound, tos.StatusCode(err))
}

func TestObjectSetEndpoint(t *testing.T) {
	var (
		env           = newTestEnv(t)
		bucket        = generateBucketName("objectset-endpoint")
		cli           = env.prepareClient(bucket)
		ctx           = context.Background()
		objectSetName = "ep/a/b"
	)
	defer func() {
		cleanBucket(t, cli, bucket)
	}()

	_, err := cli.PutBucketObjectSetConfiguration(ctx, &tos.PutBucketObjectSetConfigurationInput{
		Bucket:                 bucket,
		PathLevel:              3,
		CustomDelimiter:        "/",
		EnableDefaultObjectSet: true,
	})
	require.Nil(t, err)
	waitUntilObjectSetReady(t, bucket, cli)

	_, err = cli.PutObjectSet(ctx, &tos.PutObjectSetInput{
		Bucket:        bucket,
		ObjectSetName: objectSetName,
	})
	require.Nil(t, err)

	out, err := cli.GetObjectSetEndpoint(ctx, &tos.GetObjectSetEndpointInput{
		Bucket:        bucket,
		ObjectSetName: objectSetName + "/",
	})
	if err == nil {
		require.NotNil(t, out)
		require.GreaterOrEqual(t, len(out.Endpoints), 1)
		return
	}

	endpoint := out.Endpoints[0]
	require.NotNil(t, endpoint)
	require.NotEmpty(t, endpoint.Endpoint)
	require.NotEmpty(t, endpoint.CapName)
	require.NotEmpty(t, endpoint.S3Endpoint)

	code := tos.StatusCode(err)
	require.True(t, code == http.StatusNotFound || code == http.StatusForbidden || code == http.StatusBadRequest)
}

// putLifecycle 通过实际 SDK 入口写入规则，两个作用域共享同一组测试输入。
func (f objectSetFixture) putLifecycle(ctx context.Context, rules []tos.LifecycleRule, overlap, trash *bool, generic tos.GenericInput, byTag bool) error {
	// 1. 标签接口按规则组写入，集合接口按集合名写入。
	if byTag {
		_, err := f.client.PutObjectSetLifecycleByTag(ctx, &tos.PutObjectSetLifecycleByTagInput{
			Bucket: f.bucket, ObjectSetTagRules: []tos.ObjectSetTagLifecycleRule{{Tag: f.tag, Rules: rules}},
			AllowSameActionOverlap: overlap, IDSTrashRuleEnable: trash, GenericInput: generic})
		return err
	}
	_, err := f.client.PutObjectSetLifecycle(ctx, &tos.PutObjectSetLifecycleInput{
		Bucket: f.bucket, ObjectSetName: f.name, Rules: rules, AllowSameActionOverlap: overlap, IDSTrashRuleEnable: trash, GenericInput: generic})
	return err
}

// checkLifecycle 从服务端读取规则与开关；标签配置还必须只包含本次测试的标签。
func (f objectSetFixture) checkLifecycle(ctx context.Context, t *testing.T, byTag bool, rules []tos.LifecycleRule, overlap, trash bool) {
	t.Helper()
	// 1. 读取对应作用域的规则、标签归属及服务端生效的两个开关。
	if byTag {
		out, err := f.client.GetObjectSetLifecycleByTag(ctx, &tos.GetObjectSetLifecycleByTagInput{Bucket: f.bucket})
		checkSuccess(t, out, err, http.StatusOK)
		require.Len(t, out.ObjectSetTagRules, 1)
		require.Equal(t, f.tag, out.ObjectSetTagRules[0].Tag)
		require.ElementsMatch(t, rules, out.ObjectSetTagRules[0].Rules)
		require.Equal(t, overlap, out.AllowSameActionOverlap)
		require.Equal(t, trash, out.IDSTrashRuleEnable)
		return
	}
	out, err := f.client.GetObjectSetLifecycle(ctx, &tos.GetObjectSetLifecycleInput{Bucket: f.bucket, ObjectSetName: f.name})
	checkSuccess(t, out, err, http.StatusOK)
	require.ElementsMatch(t, rules, out.Rules)
	require.Equal(t, overlap, out.AllowSameActionOverlap)
	require.Equal(t, trash, out.IDSTrashRuleEnable)
}

// deleteLifecycle 删除测试创建的规则并验证缺失响应；桶级删除前再次检查标签归属。
func (f objectSetFixture) deleteLifecycle(ctx context.Context, t *testing.T, byTag bool) {
	t.Helper()
	// 1. 桶级删除会清除整份标签规则，仅在唯一标签匹配时执行。
	if byTag {
		get := &tos.GetObjectSetLifecycleByTagInput{Bucket: f.bucket}
		out, err := f.client.GetObjectSetLifecycleByTag(ctx, get)
		checkSuccess(t, out, err, http.StatusOK)
		require.Len(t, out.ObjectSetTagRules, 1)
		require.Equal(t, f.tag, out.ObjectSetTagRules[0].Tag)
		del, err := f.client.DeleteObjectSetLifecycleByTag(ctx, &tos.DeleteObjectSetLifecycleByTagInput{Bucket: f.bucket})
		checkSuccess(t, del, err, http.StatusNoContent)
		_, err = f.client.GetObjectSetLifecycleByTag(ctx, get)
		requireObjectSetServiceError(t, err, http.StatusNotFound, "NoSuchLifecycleConfiguration")
		return
	}
	// 2. 集合规则仅在本次创建的集合上清理。
	del, err := f.client.DeleteObjectSetLifecycle(ctx, &tos.DeleteObjectSetLifecycleInput{Bucket: f.bucket, ObjectSetName: f.name})
	checkSuccess(t, del, err, http.StatusNoContent)
	_, err = f.client.GetObjectSetLifecycle(ctx, &tos.GetObjectSetLifecycleInput{Bucket: f.bucket, ObjectSetName: f.name})
	requireObjectSetServiceError(t, err, http.StatusNotFound, "NoSuchLifecycleConfiguration")
}

// lifecycle 验证扩展字段、重叠前缀校验和两种开关的优先级；所有规则均禁用。
func (f objectSetFixture) lifecycle(ctx context.Context, t *testing.T, byTag bool) {
	// 1. 标签规则整桶共享；已有配置时让用例失败，保留现场。
	if byTag {
		_, err := f.client.GetObjectSetLifecycleByTag(ctx, &tos.GetObjectSetLifecycleByTagInput{Bucket: f.bucket})
		requireObjectSetServiceError(t, err, http.StatusNotFound, "NoSuchLifecycleConfiguration")
	}
	marker := tos.LifecycleRule{ID: "marker", Prefix: f.name + "marker/", Status: enum.LifecycleStatusDisabled,
		Expiration: &tos.Expiration{ExpiredObjectDeleteMarker: "true"},
		Filter:     &tos.LifecycleRuleFilter{Not: []tos.LifecycleNotFilter{{Prefix: f.name + "marker/keep/", Tags: []tos.Tag{{Key: "keep", Value: "yes"}}}}}}
	empty := tos.GenericInput{}
	require.NoError(t, f.putLifecycle(ctx, []tos.LifecycleRule{marker}, nil, nil, empty, byTag))
	defer f.deleteLifecycle(ctx, t, byTag)
	f.checkLifecycle(ctx, t, byTag, []tos.LifecycleRule{marker}, false, false)

	// 2. 开关省略时，旧请求头仍能通过真实服务启用重叠规则和 IDS。
	rules := []tos.LifecycleRule{
		{ID: "parent", Prefix: f.name + "a", Status: enum.LifecycleStatusDisabled, Expiration: &tos.Expiration{Days: 30}},
		{ID: "child", Prefix: f.name + "ab", Status: enum.LifecycleStatusDisabled, Expiration: &tos.Expiration{Days: 40}},
	}
	legacy := tos.GenericInput{RequestHeader: map[string]string{"x-allow-same-action-overlap": "true", "x-ids-trash-rule-enable": "true"}}
	require.NoError(t, f.putLifecycle(ctx, rules, nil, nil, legacy, byTag))
	f.checkLifecycle(ctx, t, byTag, rules, true, true)

	// 3. 显式开关覆盖冲突的标准头，通过 GET 确认两个开关独立生效。
	enabled, disabled := true, false
	headers := tos.GenericInput{RequestHeader: map[string]string{"x-tos-allow-same-action-overlap": "false", "x-tos-ids-trash-rule-enable": "true"}}
	require.NoError(t, f.putLifecycle(ctx, rules, &enabled, &disabled, headers, byTag))
	f.checkLifecycle(ctx, t, byTag, rules, true, false)
	headers.RequestHeader["x-tos-allow-same-action-overlap"] = "true"
	headers.RequestHeader["x-tos-ids-trash-rule-enable"] = "false"
	err := f.putLifecycle(ctx, rules, &disabled, &enabled, headers, byTag)
	rejected := requireObjectSetServiceError(t, err, http.StatusBadRequest, "InvalidRequest")
	require.Contains(t, rejected.Message, "overlapping prefixes")
	require.NoError(t, f.putLifecycle(ctx, rules[:1], &disabled, &enabled, headers, byTag))
	f.checkLifecycle(ctx, t, byTag, rules[:1], false, true)

	// 4. 用越界秒数触发服务端字段校验，避免依赖 GET 对秒数的展示行为。
	rules[0].Expiration.Seconds = 86401
	err = f.putLifecycle(ctx, rules[:1], nil, nil, empty, byTag)
	var invalid *tos.TosServerError
	require.ErrorAs(t, err, &invalid)
	require.Equal(t, http.StatusBadRequest, invalid.StatusCode)
	require.Equal(t, "0007-00000106", invalid.EC)

	// 5. 单独验证受桶能力约束的规则，避免为测试修改共享桶设置。
	t.Run("AccessTime", func(t *testing.T) { f.accessTimeRule(ctx, t, byTag) })
	t.Run("SkipTrash", func(t *testing.T) {
		rule := tos.LifecycleRule{ID: "skip-trash", Prefix: f.name, Status: enum.LifecycleStatusDisabled,
			Expiration: &tos.Expiration{Days: 30, SkipTrash: true}}
		err := f.putLifecycle(ctx, []tos.LifecycleRule{rule}, nil, nil, empty, byTag)
		if err != nil {
			var unsupported *tos.TosServerError
			require.ErrorAs(t, err, &unsupported)
			require.Equal(t, "0007-00001601", unsupported.EC)
			t.Logf("桶不支持 SkipTrash，已验证服务端拒绝，requestID=%s", unsupported.RequestID)
			return
		}
		f.checkLifecycle(ctx, t, byTag, []tos.LifecycleRule{rule}, false, false)
	})
}

// accessTimeRule 根据桶的实际访问跟踪状态校验服务端拒绝或完整回读。
func (f objectSetFixture) accessTimeRule(ctx context.Context, t *testing.T, byTag bool) {
	// 1. 读取桶能力，用禁用规则覆盖当前版本过期、历史版本过期及转储。
	monitor, err := f.client.GetBucketAccessMonitor(ctx, &tos.GetBucketAccessMonitorInput{Bucket: f.bucket})
	checkSuccess(t, monitor, err, http.StatusOK)
	rule := tos.LifecycleRule{ID: "access-time", Prefix: f.name, Status: enum.LifecycleStatusDisabled,
		AccessTimeExpiration:                   &tos.AccessTimeExpiration{Days: 60},
		NonCurrentVersionAccessTimeExpiration:  &tos.NonCurrentVersionAccessTimeExpiration{NonCurrentDays: 60},
		NonCurrentVersionAccessTimeTransitions: []tos.NonCurrentVersionAccessTimeTransition{{StorageClass: enum.StorageClassIa, NonCurrentDays: 30}}}
	err = f.putLifecycle(ctx, []tos.LifecycleRule{rule}, nil, nil, tos.GenericInput{}, byTag)
	// 2. 按桶的真实能力核实错误子码；支持时逐字段核对回读结果。
	if err != nil {
		serverErr := requireObjectSetServiceError(t, err, http.StatusBadRequest, "InvalidRequest")
		if serverErr.EC == "0007-00001102" {
			t.Logf("账户未开放按访问时间过期，requestID=%s", serverErr.RequestID)
			return
		}
		require.Equal(t, enum.StatusDisabled, monitor.Status)
		require.Equal(t, "0007-00000901", serverErr.EC)
		t.Logf("桶未开启访问跟踪，已验证服务端拒绝，requestID=%s", serverErr.RequestID)
		return
	}
	require.Equal(t, enum.StatusEnabled, monitor.Status)
	f.checkLifecycle(ctx, t, byTag, []tos.LifecycleRule{rule}, false, false)
}
