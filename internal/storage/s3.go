package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/Bond00700070/tgsave/internal/config"
)

// S3 puts objects via the simple HTTP `PUT bucket/key` form. We deliberately
// avoid the full AWS SDK to keep the dependency surface small — most users
// of this project will be hitting S3-compatible endpoints (R2, MinIO,
// Wasabi, B2, Garage) where signed URLs work identically.
//
// Authentication: AWS Signature V4 over the request, computed inline. If
// no access key is configured we send the request unsigned, which is
// useful for local MinIO with public buckets and integration tests.
type S3 struct {
	name         string
	bucket       string
	region       string
	endpoint     string // empty => default AWS host for region
	prefix       string
	accessKeyID  string
	secretKey    string
	usePathStyle bool
	hc           *http.Client
	now          func() time.Time
}

// NewS3FromConfig builds an S3 backend.
func NewS3FromConfig(c config.StorageConfig) (*S3, error) {
	if c.Bucket == "" {
		return nil, fmt.Errorf("s3 backend requires bucket")
	}
	if c.Region == "" && c.Endpoint == "" {
		return nil, fmt.Errorf("s3 backend requires region or endpoint")
	}
	region := c.Region
	if region == "" {
		region = "us-east-1"
	}
	return &S3{
		name:         c.Name,
		bucket:       c.Bucket,
		region:       region,
		endpoint:     strings.TrimSuffix(c.Endpoint, "/"),
		prefix:       strings.Trim(c.Prefix, "/"),
		accessKeyID:  c.AccessKeyID,
		secretKey:    c.SecretAccessKey,
		usePathStyle: c.UsePathStyle || c.Endpoint != "",
		hc:           &http.Client{Timeout: 30 * time.Minute},
		now:          time.Now,
	}, nil
}

func (s *S3) Name() string { return s.name }

func (s *S3) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	body, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	fullKey := s.fullKey(key)
	endpoint := s.requestURL(fullKey)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.ContentLength = int64(len(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if s.accessKeyID != "" {
		signV4(req, body, s.accessKeyID, s.secretKey, s.region, "s3", s.now())
	}
	resp, err := s.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if !isOK(resp.StatusCode) {
		errBody, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("PUT %s: %s: %s", endpoint, resp.Status, strings.TrimSpace(string(errBody)))
	}
	return nil
}

func (s *S3) fullKey(key string) string {
	parts := []string{}
	if s.prefix != "" {
		parts = append(parts, s.prefix)
	}
	parts = append(parts, strings.TrimLeft(key, "/"))
	return path.Join(parts...)
}

func (s *S3) requestURL(key string) string {
	host := s.endpoint
	if host == "" {
		host = fmt.Sprintf("https://s3.%s.amazonaws.com", s.region)
	}
	if s.usePathStyle {
		return fmt.Sprintf("%s/%s/%s", host, s.bucket, key)
	}
	// virtual-hosted style: https://<bucket>.s3.<region>.amazonaws.com/<key>
	return fmt.Sprintf("%s/%s", strings.Replace(host, "://", "://"+s.bucket+".", 1), key)
}
