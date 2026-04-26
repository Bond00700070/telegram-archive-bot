package storage

// AWS Signature V4 implementation. Inline so the project stays free of the
// aws-sdk-go-v2 dependency.

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	timeFormat     = "20060102T150405Z"
	dateFormat     = "20060102"
	emptyPayloadHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

func signV4(req *http.Request, body []byte, accessKey, secretKey, region, service string, now time.Time) {
	if req.Header.Get("Host") == "" {
		req.Header.Set("Host", req.Host)
	}
	now = now.UTC()
	amzDate := now.Format(timeFormat)
	dateStamp := now.Format(dateFormat)
	req.Header.Set("X-Amz-Date", amzDate)

	bodyHash := sha256Hex(body)
	if len(body) == 0 {
		bodyHash = emptyPayloadHash
	}
	req.Header.Set("X-Amz-Content-Sha256", bodyHash)

	canonReq, signedHeaders := canonicalRequest(req, bodyHash)
	credScope := dateStamp + "/" + region + "/" + service + "/aws4_request"
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credScope,
		sha256Hex([]byte(canonReq)),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+secretKey), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte(service))
	kSigning := hmacSHA256(kService, []byte("aws4_request"))
	signature := hex.EncodeToString(hmacSHA256(kSigning, []byte(stringToSign)))

	auth := fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		accessKey, credScope, signedHeaders, signature,
	)
	req.Header.Set("Authorization", auth)
}

func canonicalRequest(req *http.Request, bodyHash string) (string, string) {
	// Canonical URI: encoded path, but the path itself isn't double-encoded.
	canonURI := req.URL.EscapedPath()
	if canonURI == "" {
		canonURI = "/"
	}

	// Canonical query string: sorted, encoded.
	q := req.URL.Query()
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	qparts := make([]string, 0, len(keys))
	for _, k := range keys {
		vs := q[k]
		sort.Strings(vs)
		for _, v := range vs {
			qparts = append(qparts, url.QueryEscape(k)+"="+url.QueryEscape(v))
		}
	}
	canonQS := strings.Join(qparts, "&")

	// Canonical headers: lowercase header names, trim, sorted; include host.
	headers := map[string][]string{}
	for k, vs := range req.Header {
		lk := strings.ToLower(k)
		headers[lk] = append(headers[lk], vs...)
	}
	if _, ok := headers["host"]; !ok {
		headers["host"] = []string{req.URL.Host}
	}
	hkeys := make([]string, 0, len(headers))
	for k := range headers {
		hkeys = append(hkeys, k)
	}
	sort.Strings(hkeys)

	var hb strings.Builder
	for _, k := range hkeys {
		vals := headers[k]
		// Trim and join with comma per spec.
		trimmed := make([]string, len(vals))
		for i, v := range vals {
			trimmed[i] = strings.TrimSpace(v)
		}
		hb.WriteString(k)
		hb.WriteString(":")
		hb.WriteString(strings.Join(trimmed, ","))
		hb.WriteString("\n")
	}
	signedHeaders := strings.Join(hkeys, ";")

	canonReq := strings.Join([]string{
		req.Method,
		canonURI,
		canonQS,
		hb.String(),
		signedHeaders,
		bodyHash,
	}, "\n")
	return canonReq, signedHeaders
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func hmacSHA256(key, msg []byte) []byte {
	h := hmac.New(sha256.New, key)
	h.Write(msg)
	return h.Sum(nil)
}
