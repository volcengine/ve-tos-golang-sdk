package tests

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/volcengine/ve-tos-golang-sdk/v2/tos"
	"github.com/volcengine/ve-tos-golang-sdk/v2/tos/enum"
)

func newTosAcceleratorTestClient(t *testing.T) (*testEnv, *tos.ClientV2) {
	t.Helper()
	env := newTestEnv(t)
	require.True(t, env.endpoint != "" && env.region != "" && env.controlEndpoint != "" && env.accountId != "" && env.accessKey != "" && env.secretKey != "",
		"TOS_GO_SDK_ENDPOINT, REGION, CONTROL_ENDPOINT, ACCOUNT_ID, AK and SK are required for live requests")
	client, err := tos.NewClientV2(env.endpoint, tos.WithRegion(env.region),
		tos.WithControlEndpoint(env.controlEndpoint),
		tos.WithCredentials(tos.NewStaticCredentials(env.accessKey, env.secretKey)),
		tos.WithMaxRetryCount(0), tos.WithRequestTimeout(20*time.Second))
	require.NoError(t, err)
	return env, client
}

func TestTosAcceleratorServerContract(t *testing.T) {
	env, client := newTosAcceleratorTestClient(t)
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	name := "go-sdk-missing_" + randomString(12)
	t.Run("list", func(t *testing.T) {
		output, err := client.GetTosAccelerator(ctx, &tos.GetTosAcceleratorInput{AccountID: env.accountId})
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, output.StatusCode)
		require.NotEmpty(t, output.RequestID)
		require.NotNil(t, output.Accelerators)
		t.Logf("list status=%d count=%d request_id=%s", output.StatusCode, len(output.Accelerators), output.RequestID)
		for _, accelerator := range output.Accelerators {
			require.Nil(t, accelerator.CachePolicy)
		}
	})
	t.Run("missing instance", func(t *testing.T) {
		_, err := client.GetTosAccelerator(ctx, &tos.GetTosAcceleratorInput{AccountID: env.accountId, Name: name})
		checkTosAcceleratorServerError(t, err, http.StatusNotFound, "NoSuchAccelerator")
	})
	t.Run("visible instance lookup", func(t *testing.T) {
		listed, err := client.GetTosAccelerator(ctx, &tos.GetTosAcceleratorInput{AccountID: env.accountId})
		require.NoError(t, err)
		for _, expected := range listed.Accelerators {
			basic, err := client.GetTosAccelerator(ctx, &tos.GetTosAcceleratorInput{AccountID: env.accountId, Name: expected.Name})
			require.NoError(t, err)
			require.Equal(t, expected, basic.TosAccelerator)
			require.Nil(t, basic.Accelerators)
			t.Logf("named GET status=%d name=%s request_id=%s", basic.StatusCode, basic.Name, basic.RequestID)
			for _, verbose := range []tos.GetTosAcceleratorInput{
				{AccountID: env.accountId, Name: expected.Name, Verbose: true},
				{AccountID: env.accountId, Name: expected.Name, GenericInput: tos.GenericInput{RequestQuery: map[string]string{"verbose": "false"}}},
			} {
				detailed, err := client.GetTosAccelerator(ctx, &verbose)
				if err != nil {
					checkTosAcceleratorServerError(t, err, http.StatusConflict, "AcceleratorActionConflict")
					continue
				}
				require.Equal(t, expected.Name, detailed.Name)
				require.NotNil(t, detailed.CachePolicy)
				t.Logf("named verbose GET status=%d name=%s policies=%d request_id=%s", detailed.StatusCode, detailed.Name, len(detailed.CachePolicy), detailed.RequestID)
			}
		}
	})
	t.Run("verbose list", func(t *testing.T) {
		output, err := client.GetTosAccelerator(ctx, &tos.GetTosAcceleratorInput{AccountID: env.accountId, Verbose: true})
		if err != nil {
			// Historical ObjectSet or MRAP instances can make a detailed list fail as a whole.
			checkTosAcceleratorServerError(t, err, http.StatusConflict, "AcceleratorActionConflict")
			return
		}
		require.Equal(t, http.StatusOK, output.StatusCode)
		require.NotNil(t, output.Accelerators)
		t.Logf("verbose list status=%d count=%d request_id=%s", output.StatusCode, len(output.Accelerators), output.RequestID)
		for _, accelerator := range output.Accelerators {
			require.NotNil(t, accelerator.CachePolicy)
		}
	})
	t.Run("invalid configuration", func(t *testing.T) {
		require.NotEmpty(t, env.acceleratorAZ, "TOS_GO_SDK_ACCELERATOR_AZ is required")
		// Both the name and SRAP path are invalid, so this request cannot create an instance.
		_, err := client.PutTosAccelerator(ctx, &tos.PutTosAcceleratorInput{
			AccountID: env.accountId, Name: "invalid.name", Region: env.region, AZ: env.acceleratorAZ,
			CacheCapacity: &tos.TosAcceleratorCacheCapacity{Value: 50},
			CachePolicy:   []tos.TosAcceleratorCachePolicy{{CachePath: "invalid"}},
		})
		checkTosAcceleratorServerError(t, err, http.StatusBadRequest, "InValidaParams")
	})
	t.Run("idempotent delete", func(t *testing.T) {
		for i := 0; i < 2; i++ {
			output, err := client.DeleteTosAccelerator(ctx, &tos.DeleteTosAcceleratorInput{AccountID: env.accountId, Name: name})
			require.NoError(t, err)
			require.Equal(t, http.StatusNoContent, output.StatusCode)
			require.NotEmpty(t, output.RequestID)
			t.Logf("idempotent delete status=%d request_id=%s", output.StatusCode, output.RequestID)
		}
	})
}

func checkTosAcceleratorServerError(t *testing.T, err error, status int, code string) {
	t.Helper()
	var serverError *tos.TosServerError
	require.ErrorAs(t, err, &serverError)
	t.Logf("server status=%d code=%s request_id=%s", serverError.StatusCode, serverError.Code, serverError.RequestID)
	require.Equal(t, status, serverError.StatusCode)
	require.Equal(t, code, serverError.Code)
	require.NotEmpty(t, serverError.RequestID)
}

func TestTosAcceleratorLifecycle(t *testing.T) {
	env, client := newTosAcceleratorTestClient(t)
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	// Verify the public API is available before creating any supporting resources.
	_, err := client.GetTosAccelerator(ctx, &tos.GetTosAcceleratorInput{AccountID: env.accountId})
	require.NoError(t, err)
	require.NotEmpty(t, env.acceleratorAZ, "TOS_GO_SDK_ACCELERATOR_AZ is required")
	for _, typ := range []enum.AcceleratorType{enum.AcceleratorTypeRO, enum.AcceleratorTypeRW} {
		t.Run(string(typ), func(t *testing.T) {
			bucket := generateBucketName("tos-acc")
			_, err := client.CreateBucketV2(ctx, &tos.CreateBucketV2Input{Bucket: bucket})
			require.NoError(t, err)
			t.Logf("temporary bucket=%s", bucket)
			defer func() {
				cleanupCtx, done := context.WithTimeout(context.Background(), 30*time.Second)
				defer done()
				_, err := client.DeleteBucket(cleanupCtx, &tos.DeleteBucketInput{Bucket: bucket})
				if err != nil {
					t.Errorf("delete temporary bucket %s: %v", bucket, err)
				}
			}()
			apName := generateBucketName("tos-acc-ap")
			created, err := client.CreateAccessPoint(ctx, &tos.CreateAccessPointInput{
				AccountID: env.accountId, BucketAccountID: env.accountId, AccessPointName: apName,
				Bucket: bucket, NetworkOrigin: enum.NetworkOriginInternet,
			})
			require.NoError(t, err)
			defer func() {
				cleanupCtx, done := context.WithTimeout(context.Background(), time.Minute)
				defer done()
				for {
					_, err := client.DeleteAccessPoint(cleanupCtx, &tos.DeleteAccessPointInput{AccountID: env.accountId, AccessPointName: apName})
					if err == nil || tos.StatusCode(err) == http.StatusNotFound {
						return
					}
					if contextErr := cleanupCtx.Err(); contextErr != nil {
						t.Errorf("delete temporary access point %s: context: %v; last delete error: %v", apName, contextErr, err)
						return
					}
					time.Sleep(time.Second)
				}
			}()
			var ap *tos.GetAccessPointOutput
			require.Eventually(t, func() bool {
				ap, err = client.GetAccessPoint(ctx, &tos.GetAccessPointInput{AccountID: env.accountId, AccessPointName: apName})
				return err == nil && ap.Status == enum.AccessPointStatusEnable
			}, 30*time.Second, time.Second)
			host := strings.TrimPrefix(strings.TrimPrefix(ap.Endpoints.IntranetEndpoint, "https://"), "http://")
			host = strings.TrimSuffix(host, "/")
			require.NotEmpty(t, host)
			if !strings.HasPrefix(host, created.Alias+".") {
				host = created.Alias + "." + host
			}
			t.Logf("temporary access point=%s SRAP=%s", apName, host)
			name := "go-sdk-" + randomString(12) + "_" + env.acceleratorAZ
			input := &tos.PutTosAcceleratorInput{AccountID: env.accountId, Name: name, Region: env.region, AZ: env.acceleratorAZ,
				Type: typ, ProjectName: "default", CachePolicy: []tos.TosAcceleratorCachePolicy{{CachePath: host + "/models/", ExcludePathList: []string{"models/tmp/"}}}}
			if typ == enum.AcceleratorTypeRO {
				input.Type = "" // New instances default to RO.
				input.CacheCapacity = &tos.TosAcceleratorCacheCapacity{Value: 50}
				sync := false
				input.CachePolicy[0].IsSync = &sync
			} else {
				input.ProvisionedBandwidth = &tos.TosAcceleratorProvisionedBandwidth{Enable: false}
				ttl := int64(0)
				input.CachePolicy[0].TTL = &ttl
			}
			defer func() {
				cleanupCtx, done := context.WithTimeout(context.Background(), 30*time.Second)
				defer done()
				_, err := client.DeleteTosAccelerator(cleanupCtx, &tos.DeleteTosAcceleratorInput{AccountID: env.accountId, Name: name})
				if err != nil {
					t.Errorf("delete temporary accelerator %s: %v", name, err)
				}
			}()
			t.Logf("PUT %s name=%s", typ, name)
			put, err := client.PutTosAccelerator(ctx, input)
			if err != nil {
				var serverError *tos.TosServerError
				if errors.As(err, &serverError) {
					t.Logf("PUT failed status=%d code=%s request_id=%s", serverError.StatusCode, serverError.Code, serverError.RequestID)
				}
				// A failed PUT may have saved the configuration before SRAP binding failed.
				current, lookupErr := client.GetTosAccelerator(ctx, &tos.GetTosAcceleratorInput{AccountID: env.accountId, Name: name, Verbose: true})
				if lookupErr != nil {
					t.Logf("GET after failed PUT: %v", lookupErr)
				} else {
					t.Logf("GET after failed PUT status=%d name=%s type=%s policies=%d request_id=%s", current.StatusCode, current.Name, current.Type, len(current.CachePolicy), current.RequestID)
				}
			}
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, put.StatusCode)
			require.NotEmpty(t, put.RequestID)
			t.Logf("PUT %s status=%d name=%s request_id=%s", typ, put.StatusCode, name, put.RequestID)
			basic, err := client.GetTosAccelerator(ctx, &tos.GetTosAcceleratorInput{AccountID: env.accountId, Name: name})
			require.NoError(t, err)
			require.Equal(t, name, basic.Name)
			require.Equal(t, typ, basic.Type)
			require.Equal(t, env.region, basic.Region)
			require.Equal(t, env.acceleratorAZ, basic.AZ)
			require.Nil(t, basic.CachePolicy)
			t.Logf("GET %s status=%d name=%s request_id=%s", typ, basic.StatusCode, name, basic.RequestID)
			if typ == enum.AcceleratorTypeRO {
				require.NotNil(t, basic.CacheCapacity)
				require.Equal(t, int64(50), basic.CacheCapacity.Value)
				require.Nil(t, basic.ProvisionedBandwidth)
			} else {
				require.Nil(t, basic.CacheCapacity)
			}
			for _, verbose := range []tos.GetTosAcceleratorInput{
				{AccountID: env.accountId, Name: name, Verbose: true},
				{AccountID: env.accountId, Name: name, GenericInput: tos.GenericInput{RequestQuery: map[string]string{"verbose": "false"}}},
			} {
				var detailed *tos.GetTosAcceleratorOutput
				require.Eventually(t, func() bool {
					detailed, err = client.GetTosAccelerator(ctx, &verbose)
					return err == nil && len(detailed.CachePolicy) == 1
				}, 30*time.Second, time.Second)
				require.Equal(t, input.CachePolicy[0].CachePath, detailed.CachePolicy[0].CachePath)
				t.Logf("GET verbose %s status=%d request_id=%s", typ, detailed.StatusCode, detailed.RequestID)
				if typ == enum.AcceleratorTypeRW {
					require.Nil(t, detailed.CachePolicy[0].IsSync)
					require.NotNil(t, detailed.CachePolicy[0].TTL)
					require.Equal(t, int64(86400), *detailed.CachePolicy[0].TTL)
				} else {
					require.NotNil(t, detailed.CachePolicy[0].IsSync)
					require.False(t, *detailed.CachePolicy[0].IsSync)
					require.Nil(t, detailed.CachePolicy[0].TTL)
				}
			}
			// Replace the policy without changing capacity or bandwidth, which have cooldown limits.
			input.Type = typ
			input.CachePolicy[0].CachePath = host + "/updated-models/"
			input.CachePolicy[0].ExcludePathList = []string{"updated-models/tmp/"}
			input.CachePolicy[0].IsPinned = true
			if typ == enum.AcceleratorTypeRO {
				sync := true
				input.CachePolicy[0].IsSync = &sync
			} else {
				ttl := int64(3600)
				input.CachePolicy[0].TTL = &ttl
			}
			updated, err := client.PutTosAccelerator(ctx, input)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, updated.StatusCode)
			require.NotEmpty(t, updated.RequestID)
			t.Logf("PUT update %s status=%d name=%s request_id=%s", typ, updated.StatusCode, name, updated.RequestID)
			var readback *tos.GetTosAcceleratorOutput
			require.Eventually(t, func() bool {
				readback, err = client.GetTosAccelerator(ctx, &tos.GetTosAcceleratorInput{AccountID: env.accountId, Name: name, Verbose: true})
				return err == nil && len(readback.CachePolicy) == 1 && readback.CachePolicy[0].CachePath == input.CachePolicy[0].CachePath
			}, 30*time.Second, time.Second)
			require.Equal(t, http.StatusOK, readback.StatusCode)
			require.NotEmpty(t, readback.RequestID)
			require.Equal(t, name, readback.Name)
			require.Equal(t, typ, readback.Type)
			require.Equal(t, env.region, readback.Region)
			require.Equal(t, env.acceleratorAZ, readback.AZ)
			require.Equal(t, basic.CacheCapacity, readback.CacheCapacity)
			require.Equal(t, basic.ProvisionedBandwidth, readback.ProvisionedBandwidth)
			require.Equal(t, input.CachePolicy, readback.CachePolicy)
			t.Logf("GET update %s status=%d cache_path=%s pinned=%t request_id=%s", typ, readback.StatusCode,
				readback.CachePolicy[0].CachePath, readback.CachePolicy[0].IsPinned, readback.RequestID)

			// Repeating the full configuration must keep the updated state.
			repeated, err := client.PutTosAccelerator(ctx, input)
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, repeated.StatusCode)
			require.NotEmpty(t, repeated.RequestID)
			t.Logf("PUT repeat %s status=%d request_id=%s", typ, repeated.StatusCode, repeated.RequestID)
			var repeatedReadback *tos.GetTosAcceleratorOutput
			require.Eventually(t, func() bool {
				repeatedReadback, err = client.GetTosAccelerator(ctx, &tos.GetTosAcceleratorInput{AccountID: env.accountId, Name: name, Verbose: true})
				return err == nil && reflect.DeepEqual(readback.TosAccelerator, repeatedReadback.TosAccelerator)
			}, 30*time.Second, time.Second)
			require.Equal(t, http.StatusOK, repeatedReadback.StatusCode)
			require.NotEmpty(t, repeatedReadback.RequestID)
			t.Logf("GET repeat %s status=%d request_id=%s", typ, repeatedReadback.StatusCode, repeatedReadback.RequestID)
			for i := 0; i < 2; i++ {
				deleted, err := client.DeleteTosAccelerator(ctx, &tos.DeleteTosAcceleratorInput{AccountID: env.accountId, Name: name})
				require.NoError(t, err)
				require.Equal(t, http.StatusNoContent, deleted.StatusCode)
				t.Logf("DELETE %s status=%d request_id=%s", typ, deleted.StatusCode, deleted.RequestID)
			}
			_, err = client.GetTosAccelerator(ctx, &tos.GetTosAcceleratorInput{AccountID: env.accountId, Name: name})
			checkTosAcceleratorServerError(t, err, http.StatusNotFound, "NoSuchAccelerator")
		})
	}
}
