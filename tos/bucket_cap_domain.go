package tos

import (
	"net/url"
	"strings"
)

const bucketCAPHTTPScheme = "https"

func validateBucketCAPEndpoint(endpoint string) error {
	if strings.Count(endpoint, "{bucket}") != 1 {
		return newTosClientError("bucket CAP endpoint must contain exactly one {bucket} placeholder", nil)
	}
	if !strings.Contains(endpoint, "://") {
		endpoint = "https://" + endpoint
	}
	u, err := url.Parse(strings.Replace(endpoint, "{bucket}", "bucket", 1))
	if err != nil || (u.Scheme != "http" && u.Scheme != bucketCAPHTTPScheme) || u.Hostname() == "" ||
		u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" ||
		strings.ContainsAny(strings.Replace(endpoint, "{bucket}", "", 1), "{}") {
		return newTosClientError("invalid bucket CAP endpoint template", err)
	}
	return validateBucketCAPHostname(u.Hostname())
}

func validateBucketCAPHostname(host string) error {
	if len(host) > 253 {
		return newTosClientError("bucket CAP hostname exceeds 253 bytes", nil)
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return newTosClientError("invalid bucket CAP DNS label", nil)
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return newTosClientError("invalid bucket CAP DNS label", nil)
			}
		}
	}
	return nil
}

func (rb *requestBuilder) validateBucketCAPRequest() error {
	if !rb.IsBucketCAPDomain {
		return nil
	}
	if rb.IsCustomDomain {
		return newTosClientError("bucket CAP and custom domain modes are mutually exclusive", nil)
	}
	if err := validateBucketCAPEndpoint(rb.Scheme + "://" + rb.Host); err != nil {
		return err
	}
	if err := IsValidBucketName(rb.Bucket); err != nil {
		return err
	}
	host, _ := rb.hostPath()
	u, err := url.Parse(rb.Scheme + "://" + host)
	if err != nil {
		return newTosClientError("invalid bucket CAP host", err)
	}
	return validateBucketCAPHostname(u.Hostname())
}
