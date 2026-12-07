package tos

import (
	"context"
	"io/ioutil"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFetchObjectExpiresHeader(t *testing.T) {
	const sourceURL = "https://example.com/source.txt"
	twoDays := int64(2)
	var zeroDays int64
	for _, test := range []struct {
		name string
		days *int64
		want []string
	}{
		{name: "positive", days: &twoDays, want: []string{"2"}},
		{name: "explicit zero", days: &zeroDays, want: []string{"0"}},
		{name: "unset"},
	} {
		t.Run(test.name, func(t *testing.T) {
			client, err := NewClientV2("tos-cn-beijing.volces.com",
				WithHTTPTransport(requestRoundTripperFunc(func(req *http.Request) (*http.Response, error) {
					require.Equal(t, test.want, req.Header["X-Tos-Object-Expires"])
					require.Equal(t, "test", req.Header.Get("X-Tos-Meta-Source"))
					body, err := ioutil.ReadAll(req.Body)
					require.NoError(t, err)
					require.JSONEq(t, `{"URL":"https://example.com/source.txt"}`, string(body))
					return &http.Response{
						StatusCode: http.StatusOK,
						Body:       ioutil.NopCloser(strings.NewReader(`{"ETag":"test-etag"}`)),
						Request:    req,
					}, nil
				})))
			require.NoError(t, err)
			defer client.Close()

			_, err = client.FetchObjectV2(context.Background(), &FetchObjectInputV2{
				Bucket:        "fetch-bucket",
				Key:           "destination.txt",
				URL:           sourceURL,
				ObjectExpires: test.days,
				Meta:          map[string]string{"source": "test"},
			})
			require.NoError(t, err)

			bucket, err := client.Bucket("fetch-bucket")
			require.NoError(t, err)
			_, err = bucket.FetchObject(context.Background(), &FetchObjectInput{
				Key:           "destination.txt",
				URL:           sourceURL,
				ObjectExpires: test.days,
			}, WithMeta("source", "test"))
			require.NoError(t, err)
		})
	}
}
