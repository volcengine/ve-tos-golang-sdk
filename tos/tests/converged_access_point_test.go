package tests

import (
	"context"
	"encoding/json"
	"io/ioutil"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/volcengine/ve-tos-golang-sdk/v2/tos"
)

func capIntegrationClient(t *testing.T) (*testEnv, *tos.ClientV2) {
	t.Helper()
	env := newTestEnv(t)
	if env.accessKey == "" || env.secretKey == "" || env.endpoint == "" || env.region == "" || env.accountId == "" {
		t.Skip("requires TOS_GO_SDK_AK, TOS_GO_SDK_SK, TOS_GO_SDK_ENDPOINT, TOS_GO_SDK_REGION and TOS_GO_SDK_ACCOUNT_ID")
	}
	client := env.prepareClient("")
	return env, client
}

func createIntegrationCAP(t *testing.T, client *tos.ClientV2, account, plane string) string {
	t.Helper()
	name := "go-sdk-cap-" + strings.ToLower(randomString(12))
	out, err := client.CreateConvergedAccessPoint(context.Background(), &tos.CreateConvergedAccessPointInput{
		AccountID: account, Name: name, NetPlane: plane,
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, out.StatusCode)
	require.NotEmpty(t, out.RequestID)
	require.NotEmpty(t, out.ID)
	require.Equal(t, name, out.Name)
	return name
}

func waitIntegrationCAPReady(t *testing.T, client *tos.ClientV2, account, name string) *tos.GetConvergedAccessPointOutput {
	t.Helper()
	deadline := time.Now().Add(10 * time.Minute)
	for time.Now().Before(deadline) {
		out, err := client.GetConvergedAccessPoint(context.Background(), &tos.GetConvergedAccessPointInput{AccountID: account, Name: name})
		require.NoError(t, err)
		if out.Status == "READY" {
			require.True(t, out.Available)
			return out
		}
		require.NotEqual(t, "FAILED", out.Status, "CAP %s failed: %+v", name, out.Failure)
		time.Sleep(3 * time.Second)
	}
	t.Fatalf("CAP %s did not reach READY", name)
	return nil
}

func deleteIntegrationCAP(t *testing.T, client *tos.ClientV2, account, name string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Minute)
	accepted := false
	for time.Now().Before(deadline) {
		out, err := client.GetConvergedAccessPoint(context.Background(), &tos.GetConvergedAccessPointInput{AccountID: account, Name: name})
		if tos.StatusCode(err) == http.StatusNotFound {
			return
		}
		require.NoError(t, err)
		if !accepted && out.Status != "UPDATING" {
			deleted, err := client.DeleteConvergedAccessPoint(context.Background(), &tos.DeleteConvergedAccessPointInput{AccountID: account, Name: name})
			require.NoError(t, err)
			require.Equal(t, http.StatusNoContent, deleted.StatusCode)
			require.NotEmpty(t, deleted.RequestID)
			accepted = true
		}
		time.Sleep(3 * time.Second)
	}
	t.Fatalf("CAP %s was not deleted", name)
}

func TestConvergedAccessPointBucketDomain(t *testing.T) {
	env, client := capIntegrationClient(t)
	defer client.Close()
	ctx := context.Background()
	bucket := generateBucketName("cap")
	_, err := client.CreateBucketV2(ctx, &tos.CreateBucketV2Input{Bucket: bucket})
	require.NoError(t, err)
	defer cleanBucket(t, client, bucket)
	name := createIntegrationCAP(t, client, env.accountId, "public")
	defer deleteIntegrationCAP(t, client, env.accountId, name)
	_, err = client.PutConvergedAccessPointResource(ctx, &tos.PutConvergedAccessPointResourceInput{
		AccountID: env.accountId, Name: name,
		ResourceType: tos.CAPResource{Type: "Bucket", Buckets: []tos.CAPResourceBucket{
			{Bucket: bucket, BucketAccountID: env.accountId, Region: env.region},
		}},
	})
	require.NoError(t, err)
	_, err = client.PutConvergedAccessPointDomainResolution(ctx, &tos.PutConvergedAccessPointDomainResolutionInput{
		AccountID: env.accountId, Name: name, DomainResolution: tos.CAPDomainResolution{DomainType: "CAPDomain"},
	})
	require.NoError(t, err)
	cap := waitIntegrationCAPReady(t, client, env.accountId, name)
	require.NotNil(t, cap.Resource)
	require.Equal(t, bucket, cap.Resource.Buckets[0].Bucket)
	require.NotNil(t, cap.DomainResolution)
	template := cap.DomainResolution.BucketEndpointTemplate
	require.Equal(t, 1, strings.Count(template, "{bucket}"))

	page, err := client.ListConvergedAccessPoints(ctx, &tos.ListConvergedAccessPointsInput{AccountID: env.accountId, MaxResult: 1})
	require.NoError(t, err)
	require.LessOrEqual(t, len(page.ConvergedAccessPoints), 1)
	if page.IsTruncated {
		require.NotEmpty(t, page.ConvergedAccessPoints)
		require.NotEmpty(t, page.NextToken)
		next, err := client.ListConvergedAccessPoints(ctx, &tos.ListConvergedAccessPointsInput{
			AccountID: env.accountId, MaxResult: 1, NextToken: page.NextToken,
		})
		require.NoError(t, err)
		require.NotEmpty(t, next.ConvergedAccessPoints)
		require.NotEqual(t, page.ConvergedAccessPoints[0].ID, next.ConvergedAccessPoints[0].ID)
	}

	endpoint, err := url.Parse(env.endpoint)
	require.NoError(t, err)
	scheme := endpoint.Scheme
	if scheme == "" {
		scheme = "https"
	}
	dataClient, err := tos.NewClientV2(scheme+"://"+template, tos.WithRegion(env.region),
		tos.WithCredentials(tos.NewStaticCredentials(env.accessKey, env.secretKey)), tos.WithBucketCAPDomain(true))
	require.NoError(t, err)
	defer dataClient.Close()
	key, content := "cap/中文 空格.txt", "CAP SDK integration test\n"
	_, err = dataClient.PutObjectV2(ctx, &tos.PutObjectV2Input{
		PutObjectBasicInput: tos.PutObjectBasicInput{Bucket: bucket, Key: key}, Content: strings.NewReader(content),
	})
	require.NoError(t, err)
	assertContent := func(objectKey string) {
		out, err := dataClient.GetObjectV2(ctx, &tos.GetObjectV2Input{Bucket: bucket, Key: objectKey})
		require.NoError(t, err)
		defer out.Content.Close()
		body, err := ioutil.ReadAll(out.Content)
		require.NoError(t, err)
		require.Equal(t, content, string(body))
	}
	assertContent(key)
	head, err := dataClient.HeadObjectV2(ctx, &tos.HeadObjectV2Input{Bucket: bucket, Key: key})
	require.NoError(t, err)
	require.Equal(t, int64(len(content)), head.ContentLength)
	objects, err := dataClient.ListObjectsV2(ctx, &tos.ListObjectsV2Input{Bucket: bucket, ListObjectsInput: tos.ListObjectsInput{Prefix: "cap/"}})
	require.NoError(t, err)
	require.NotEmpty(t, objects.Contents)
	require.Equal(t, key, objects.Contents[0].Key)
	signed, err := dataClient.PreSignedURL(&tos.PreSignedURLInput{HTTPMethod: http.MethodGet, Bucket: bucket, Key: key})
	require.NoError(t, err)
	u, err := url.Parse(signed.SignedUrl)
	require.NoError(t, err)
	require.Equal(t, strings.ReplaceAll(template, "{bucket}", bucket), u.Hostname())
	response, err := (&http.Client{Timeout: 30 * time.Second}).Get(signed.SignedUrl)
	require.NoError(t, err)
	defer response.Body.Close()
	require.Equal(t, http.StatusOK, response.StatusCode)
	body, err := ioutil.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, content, string(body))
	copyKey, resumedKey := "cap/copied.txt", "cap/resumed.txt"
	_, err = dataClient.CopyObject(ctx, &tos.CopyObjectInput{Bucket: bucket, Key: copyKey, SrcBucket: bucket, SrcKey: key})
	require.NoError(t, err)
	assertContent(copyKey)
	_, err = dataClient.ResumableCopyObject(ctx, &tos.ResumableCopyObjectInput{
		CreateMultipartUploadV2Input: tos.CreateMultipartUploadV2Input{Bucket: bucket, Key: resumedKey},
		SrcBucket:                    bucket, SrcKey: key, EnableCheckpoint: false, TaskNum: 1, PartSize: 5 * 1024 * 1024,
	})
	require.NoError(t, err)
	assertContent(resumedKey)
	require.True(t, dataClient.RefreshEndpointRegion(scheme+"://"+template, ""))
	assertContent(key)
	for _, objectKey := range []string{key, copyKey, resumedKey} {
		_, err = dataClient.DeleteObjectV2(ctx, &tos.DeleteObjectV2Input{Bucket: bucket, Key: objectKey})
		require.NoError(t, err)
	}
	deleteIntegrationCAP(t, client, env.accountId, name)
	_, err = client.DeleteConvergedAccessPoint(ctx, &tos.DeleteConvergedAccessPointInput{AccountID: env.accountId, Name: name})
	require.NoError(t, err)
}

func TestConvergedAccessPointObjectSet(t *testing.T) {
	env, client := capIntegrationClient(t)
	defer client.Close()
	ctx := context.Background()
	name := createIntegrationCAP(t, client, env.accountId, "public")
	defer deleteIntegrationCAP(t, client, env.accountId, name)
	_, err := client.PutConvergedAccessPointObjectSet(ctx, &tos.PutConvergedAccessPointObjectSetInput{
		AccountID: env.accountId, Name: name, ObjectSetRule: tos.CAPObjectSetRule{Status: "Enabled"},
	})
	require.NoError(t, err)
	_, err = client.PutConvergedAccessPointDomainResolution(ctx, &tos.PutConvergedAccessPointDomainResolutionInput{
		AccountID: env.accountId, Name: name, DomainResolution: tos.CAPDomainResolution{DomainType: "CAPDomain"},
	})
	require.NoError(t, err)
	cap := waitIntegrationCAPReady(t, client, env.accountId, name)
	require.NotNil(t, cap.ObjectSet)
	require.Equal(t, "Enabled", cap.ObjectSet.Status)
	require.NotNil(t, cap.Resource)
	require.Equal(t, "AnyObjectSet", cap.Resource.Type)
}

func TestConvergedAccessPointPrivateSubnetUpdate(t *testing.T) {
	vpcID, sgID := os.Getenv("TOS_GO_SDK_CAP_VPC_ID"), os.Getenv("TOS_GO_SDK_CAP_SECURITY_GROUP_ID")
	if vpcID == "" || sgID == "" || os.Getenv("TOS_GO_SDK_CAP_SUBNETS") == "" {
		t.Skip("requires TOS_GO_SDK_CAP_VPC_ID, TOS_GO_SDK_CAP_SECURITY_GROUP_ID and TOS_GO_SDK_CAP_SUBNETS")
	}
	var subnets []tos.CAPSubnet
	require.NoError(t, json.Unmarshal([]byte(os.Getenv("TOS_GO_SDK_CAP_SUBNETS")), &subnets))
	require.GreaterOrEqual(t, len(subnets), 2, "at least two subnets are required")
	env, client := capIntegrationClient(t)
	defer client.Close()
	ctx := context.Background()
	name := createIntegrationCAP(t, client, env.accountId, "private")
	defer deleteIntegrationCAP(t, client, env.accountId, name)
	_, err := client.PutConvergedAccessPointResource(ctx, &tos.PutConvergedAccessPointResourceInput{
		AccountID: env.accountId, Name: name, ResourceType: tos.CAPResource{Type: "AnyBucket"},
	})
	require.NoError(t, err)
	rule := tos.CAPIPRule{Type: "VpcIP", VpcID: vpcID, SecurityGroupID: sgID, Subnets: subnets[:1]}
	_, err = client.PutConvergedAccessPointIPRule(ctx, &tos.PutConvergedAccessPointIPRuleInput{AccountID: env.accountId, Name: name, IPRule: rule})
	require.NoError(t, err)
	_, err = client.PutConvergedAccessPointDomainResolution(ctx, &tos.PutConvergedAccessPointDomainResolutionInput{
		AccountID: env.accountId, Name: name, DomainResolution: tos.CAPDomainResolution{DomainType: "CAPDomain"},
	})
	require.NoError(t, err)
	cap := waitIntegrationCAPReady(t, client, env.accountId, name)
	require.NotNil(t, cap.IPRule)
	require.Equal(t, subnets[0].SubnetID, cap.IPRule.Subnets[0].SubnetID)
	rule.Subnets = subnets
	_, err = client.PutConvergedAccessPointIPRule(ctx, &tos.PutConvergedAccessPointIPRuleInput{AccountID: env.accountId, Name: name, IPRule: rule})
	require.NoError(t, err)
	cap = waitIntegrationCAPReady(t, client, env.accountId, name)
	require.NotNil(t, cap.IPRule)
	require.ElementsMatch(t, subnets, cap.IPRule.Subnets)
}

func TestConvergedAccessPointCustomEndpoint(t *testing.T) {
	domain := os.Getenv("TOS_GO_SDK_CAP_CUSTOM_DOMAIN")
	if domain == "" {
		t.Skip("requires an unused TOS_GO_SDK_CAP_CUSTOM_DOMAIN available to the test account")
	}
	env, client := capIntegrationClient(t)
	defer client.Close()
	ctx := context.Background()
	name := "go-sdk-cap-" + strings.ToLower(randomString(12))
	proof, err := client.PutConvergedAccessPointCustomEndpointToken(ctx, &tos.PutConvergedAccessPointCustomEndpointTokenInput{
		AccountID: env.accountId, Name: name, CustomEndpointRule: tos.CAPCustomEndpointRule{Domain: domain},
	})
	require.NoError(t, err)
	require.Equal(t, domain, proof.CustomDomainToken.Domain)
	// Proof operations run before CAP creation. Exempt accounts may have no stored token.
	status, err := client.GetConvergedAccessPointCustomEndpointToken(ctx, &tos.GetConvergedAccessPointCustomEndpointTokenInput{
		AccountID: env.accountId, Name: name, Domain: domain,
	})
	if err != nil && proof.CustomDomainToken.Token == "" && proof.CustomDomainToken.Verified {
		require.Equal(t, http.StatusNotFound, tos.StatusCode(err), "exempt accounts have no stored verification record")
	} else {
		require.NoError(t, err)
		require.Equal(t, domain, status.CustomDomainToken.Domain)
		if proof.CustomDomainToken.Token != "" {
			require.Equal(t, proof.CustomDomainToken.Token, status.CustomDomainToken.Token)
		}
	}
	require.True(t, proof.CustomDomainToken.Verified, "complete domain ownership verification before running the binding test")
	_, err = client.CreateConvergedAccessPoint(ctx, &tos.CreateConvergedAccessPointInput{AccountID: env.accountId, Name: name, NetPlane: "private"})
	require.NoError(t, err)
	defer deleteIntegrationCAP(t, client, env.accountId, name)
	_, err = client.PutConvergedAccessPointResource(ctx, &tos.PutConvergedAccessPointResourceInput{
		AccountID: env.accountId, Name: name, ResourceType: tos.CAPResource{Type: "AnyBucket"},
	})
	require.NoError(t, err)
	_, err = client.PutConvergedAccessPointIPRule(ctx, &tos.PutConvergedAccessPointIPRuleInput{
		AccountID: env.accountId, Name: name, IPRule: tos.CAPIPRule{Type: "ShardVpcIP"},
	})
	require.NoError(t, err)
	_, err = client.PutConvergedAccessPointCustomEndpoint(ctx, &tos.PutConvergedAccessPointCustomEndpointInput{
		AccountID: env.accountId, Name: name, CustomEndpointRule: tos.CAPCustomEndpointRule{Domain: domain, Protocol: "tos"},
	})
	require.NoError(t, err)
	cap := waitIntegrationCAPReady(t, client, env.accountId, name)
	require.NotNil(t, cap.CustomEndpoint)
	require.Equal(t, domain, cap.CustomEndpoint.Domain)
	require.NotEmpty(t, cap.CustomEndpoint.Cname)
	marker := ""
	for {
		page, err := client.ListConvergedAccessPointCustomEndpointCaps(ctx, &tos.ListConvergedAccessPointCustomEndpointCapsInput{
			AccountID: env.accountId, MaxResult: 100, NextToken: marker,
		})
		require.NoError(t, err)
		found := false
		for _, item := range page.ConvergedAccessPoints {
			found = found || item.ID == cap.ID
		}
		if found {
			break
		}
		require.True(t, page.IsTruncated, "custom endpoint CAP was not listed")
		require.NotEmpty(t, page.NextToken)
		require.NotEqual(t, marker, page.NextToken)
		marker = page.NextToken
	}
	unbound, err := client.DeleteConvergedAccessPointCustomEndpoint(ctx, &tos.DeleteConvergedAccessPointCustomEndpointInput{
		AccountID: env.accountId, Name: name, Domain: domain,
	})
	require.NoError(t, err)
	require.Equal(t, http.StatusNoContent, unbound.StatusCode)
}
