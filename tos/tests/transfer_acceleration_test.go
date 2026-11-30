package tests

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/volcengine/ve-tos-golang-sdk/v2/tos"
	"github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

func TestBucketTransferAcceleration(t *testing.T) {
	env := newTestEnv(t)
	require.True(t, env.endpoint != "" && env.region != "" && env.accessKey != "" && env.secretKey != "",
		"TOS_GO_SDK_ENDPOINT, TOS_GO_SDK_REGION, TOS_GO_SDK_AK and TOS_GO_SDK_SK are required for live requests")
	client, err := tos.NewClientV2(env.endpoint,
		tos.WithRegion(env.region),
		tos.WithCredentials(tos.NewStaticCredentials(env.accessKey, env.secretKey)),
		tos.WithMaxRetryCount(0),
		tos.WithRequestTimeout(15*time.Second))
	require.NoError(t, err)
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	bucket := generateBucketName("transfer-acceleration")
	created, err := client.CreateBucketV2(ctx, &tos.CreateBucketV2Input{Bucket: bucket})
	require.NoError(t, err)
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		deleted, err := client.DeleteBucket(cleanupCtx, &tos.DeleteBucketInput{Bucket: bucket})
		if err != nil {
			t.Errorf("delete temporary bucket %s: %v", bucket, err)
			return
		}
		require.Equal(t, http.StatusNoContent, deleted.StatusCode)
		require.NotEmpty(t, deleted.RequestID)
		t.Logf("delete status=%d request_id=%s", deleted.StatusCode, deleted.RequestID)
	}()
	require.Equal(t, http.StatusOK, created.StatusCode)
	require.NotEmpty(t, created.RequestID)
	t.Logf("create status=%d request_id=%s bucket=%s", created.StatusCode, created.RequestID, bucket)

	getInput := &tos.GetBucketTransferAccelerationInput{Bucket: bucket}
	initial, err := client.GetBucketTransferAcceleration(ctx, getInput)
	require.Nil(t, initial)
	var unconfigured *tos.TosServerError
	require.ErrorAs(t, err, &unconfigured)
	require.Equal(t, http.StatusNotFound, unconfigured.StatusCode)
	require.Equal(t, "NoSuchTransferAccelerationConfiguration", unconfigured.Code)
	require.NotEmpty(t, unconfigured.RequestID)
	t.Logf("GET initial status=%d code=%s request_id=%s", unconfigured.StatusCode, unconfigured.Code, unconfigured.RequestID)

	putInput := &tos.PutBucketTransferAccelerationInput{Bucket: bucket}
	// Disable acceleration before deleting the bucket if the lifecycle check exits early.
	disableOnCleanup := true
	defer func() {
		if !disableOnCleanup {
			return
		}
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		putInput.TransferAccelerationConfiguration.Enabled = enum.TransferAccelerationDisabled
		if _, err := client.PutBucketTransferAcceleration(cleanupCtx, putInput); err != nil {
			t.Errorf("disable transfer acceleration on temporary bucket %s: %v", bucket, err)
		}
	}()

	for _, enabled := range []enum.TransferAccelerationStatusType{
		enum.TransferAccelerationEnabled,
		enum.TransferAccelerationDisabled,
	} {
		putInput.TransferAccelerationConfiguration.Enabled = enabled
		put, err := client.PutBucketTransferAcceleration(ctx, putInput)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, put.StatusCode)
		require.NotEmpty(t, put.RequestID)
		t.Logf("PUT enabled=%s status=%d request_id=%s", enabled, put.StatusCode, put.RequestID)

		get, err := client.GetBucketTransferAcceleration(ctx, getInput)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, get.StatusCode)
		require.NotEmpty(t, get.RequestID)
		require.NotNil(t, get.TransferAccelerationConfiguration)
		require.Equal(t, enabled, get.TransferAccelerationConfiguration.Enabled)
		t.Logf("GET enabled=%s status=%d request_id=%s", get.TransferAccelerationConfiguration.Enabled, get.StatusCode, get.RequestID)
	}
	disableOnCleanup = false
}
