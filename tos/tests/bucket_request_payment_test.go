package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/volcengine/ve-tos-golang-sdk/v2/tos"
	"github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

func TestBucketRequestPayment(t *testing.T) {
	env := newTestEnv(t)
	require.True(t, env.endpoint != "" && env.region != "" && env.accessKey != "" && env.secretKey != "",
		"TOS_GO_SDK_ENDPOINT, TOS_GO_SDK_REGION, TOS_GO_SDK_AK and TOS_GO_SDK_SK are required for live requests")
	client, err := tos.NewClientV2(env.endpoint,
		tos.WithRegion(env.region),
		tos.WithCredentials(tos.NewStaticCredentials(env.accessKey, env.secretKey)),
		tos.WithMaxRetryCount(2),
		tos.WithRequestTimeout(15*time.Second))
	require.NoError(t, err)
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	bucket := generateBucketName("request-payment")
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
		t.Logf("deleted temporary bucket=%s status=%d request_id=%s", bucket, deleted.StatusCode, deleted.RequestID)
	}()
	require.Equal(t, http.StatusOK, created.StatusCode)
	t.Logf("endpoint=%s region=%s temporary_bucket=%s", env.endpoint, env.region, bucket)

	initial, err := client.GetBucketRequestPayment(ctx, &tos.GetBucketRequestPaymentInput{Bucket: bucket})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, initial.StatusCode)
	require.NotEmpty(t, initial.RequestID)
	require.Equal(t, enum.PayerBucketOwner, initial.Payer)
	t.Logf("initial GET status=%d payer=%s request_id=%s", initial.StatusCode, initial.Payer, initial.RequestID)
	serialized, err := json.Marshal(initial)
	require.NoError(t, err)
	var serializedInfo tos.RequestInfo
	require.NoError(t, json.Unmarshal(serialized, &serializedInfo))
	require.Equal(t, initial.RequestInfo, serializedInfo)

	for _, payer := range []enum.PayerType{enum.PayerRequester, enum.PayerBucketOwner} {
		putOutput, err := client.PutBucketRequestPayment(ctx, &tos.PutBucketRequestPaymentInput{
			Bucket: bucket,
			Payer:  payer,
			GenericInput: tos.GenericInput{
				RequestHeader: map[string]string{"x-tos-request-payer": "requester"},
			},
		})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, putOutput.StatusCode)
		require.NotEmpty(t, putOutput.RequestID)
		t.Logf("PUT status=%d payer=%s request_id=%s", putOutput.StatusCode, payer, putOutput.RequestID)

		getOutput, err := client.GetBucketRequestPayment(ctx, &tos.GetBucketRequestPaymentInput{Bucket: bucket})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, getOutput.StatusCode)
		require.NotEmpty(t, getOutput.RequestID)
		require.Equal(t, payer, getOutput.Payer)
		t.Logf("GET status=%d payer=%s request_id=%s", getOutput.StatusCode, getOutput.Payer, getOutput.RequestID)
	}

	emptyOutput, err := client.PutBucketRequestPayment(ctx, &tos.PutBucketRequestPaymentInput{Bucket: bucket})
	require.Error(t, err)
	require.Nil(t, emptyOutput)
	var emptyPayerError *tos.TosClientError
	require.ErrorAs(t, err, &emptyPayerError)

	invalidOutput, err := client.PutBucketRequestPayment(ctx, &tos.PutBucketRequestPaymentInput{Bucket: bucket, Payer: "InvalidPayer"})
	require.Error(t, err)
	require.Nil(t, invalidOutput)
	var invalidPayerError *tos.TosServerError
	require.ErrorAs(t, err, &invalidPayerError)
	require.Equal(t, http.StatusBadRequest, invalidPayerError.StatusCode)
	require.NotEmpty(t, invalidPayerError.RequestID)
	t.Logf("PUT invalid payer status=%d code=%s request_id=%s", invalidPayerError.StatusCode, invalidPayerError.Code, invalidPayerError.RequestID)

	missingBucket := generateBucketName("payment-missing")
	getOutput, err := client.GetBucketRequestPayment(ctx, &tos.GetBucketRequestPaymentInput{Bucket: missingBucket})
	require.Error(t, err)
	require.Nil(t, getOutput)
	var getError *tos.TosServerError
	require.ErrorAs(t, err, &getError)
	require.Equal(t, http.StatusNotFound, getError.StatusCode)
	require.NotEmpty(t, getError.RequestID)
	t.Logf("GET missing bucket status=%d code=%s request_id=%s", getError.StatusCode, getError.Code, getError.RequestID)

	putOutput, err := client.PutBucketRequestPayment(ctx, &tos.PutBucketRequestPaymentInput{Bucket: missingBucket, Payer: enum.PayerBucketOwner})
	require.Error(t, err)
	require.Nil(t, putOutput)
	var putError *tos.TosServerError
	require.ErrorAs(t, err, &putError)
	require.Equal(t, http.StatusNotFound, putError.StatusCode)
	require.NotEmpty(t, putError.RequestID)
	t.Logf("PUT missing bucket status=%d code=%s request_id=%s", putError.StatusCode, putError.Code, putError.RequestID)
}
