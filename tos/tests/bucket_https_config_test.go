package tests

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/volcengine/ve-tos-golang-sdk/v2/tos"
)

func TestBucketHttpsConfig(t *testing.T) {
	env := newTestEnv(t)
	if env.endpoint == "" || env.region == "" || env.accessKey == "" || env.secretKey == "" {
		t.Skip("TOS_GO_SDK_ENDPOINT, TOS_GO_SDK_REGION, TOS_GO_SDK_AK and TOS_GO_SDK_SK are required")
	}
	client, err := tos.NewClientV2(env.endpoint,
		tos.WithRegion(env.region),
		tos.WithCredentials(tos.NewStaticCredentials(env.accessKey, env.secretKey)),
		tos.WithRequestTimeout(10*time.Second))
	require.NoError(t, err)
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	bucket := generateBucketName("https-config")
	created, err := client.CreateBucketV2(ctx, &tos.CreateBucketV2Input{Bucket: bucket})
	require.NoError(t, err)
	t.Logf("created temporary bucket %s, status=%d request_id=%s", bucket, created.StatusCode, created.RequestID)
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cleanupCancel()
		deleted, err := client.DeleteBucket(cleanupCtx, &tos.DeleteBucketInput{Bucket: bucket})
		if err != nil {
			t.Errorf("delete temporary bucket %s: %v", bucket, err)
			return
		}
		require.Equal(t, http.StatusNoContent, deleted.StatusCode)
		t.Logf("deleted temporary bucket %s, status=%d request_id=%s", bucket, deleted.StatusCode, deleted.RequestID)
	}()

	for _, config := range []tos.TLSConfig{
		{Enable: true, MinTLSVersion: "TLSv1.2", MaxTLSVersion: "TLSv1.3"},
		{Enable: false},
	} {
		put, err := client.PutBucketHttpsConfig(ctx, &tos.PutBucketHttpsConfigInput{Bucket: bucket, TLS: config})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, put.StatusCode)
		require.NotEmpty(t, put.RequestID)
		t.Logf("PUT status=%d request_id=%s TLS=%+v", put.StatusCode, put.RequestID, config)

		get, err := client.GetBucketHttpsConfig(ctx, &tos.GetBucketHttpsConfigInput{Bucket: bucket})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, get.StatusCode)
		require.NotEmpty(t, get.RequestID)
		t.Logf("GET status=%d request_id=%s TLS=%+v", get.StatusCode, get.RequestID, get.TLS)
		require.Equal(t, config.Enable, get.TLS.Enable)
		if config.Enable {
			require.Equal(t, config.MinTLSVersion, get.TLS.MinTLSVersion)
			require.Equal(t, config.MaxTLSVersion, get.TLS.MaxTLSVersion)
		}
	}
}
