package storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Bond00700070/tgsave/internal/config"
)

// stubS3 records the most recent PUT.
type stubS3 struct {
	mu          sync.Mutex
	method      string
	path        string
	host        string
	contentType string
	body        []byte
	auth        string
	amzDate     string
	require200  bool
}

func (s *stubS3) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.method = r.Method
		s.path = r.URL.Path
		s.host = r.Host
		s.contentType = r.Header.Get("Content-Type")
		s.auth = r.Header.Get("Authorization")
		s.amzDate = r.Header.Get("X-Amz-Date")
		body, _ := io.ReadAll(r.Body)
		s.body = body
		w.WriteHeader(http.StatusOK)
	})
}

func TestS3_Put_PathStyle_NoAuth(t *testing.T) {
	stub := &stubS3{}
	srv := httptest.NewServer(stub.handler())
	defer srv.Close()
	b, err := NewS3FromConfig(config.StorageConfig{
		Name: "s3", Type: "s3",
		Bucket: "my-bucket", Region: "us-east-1",
		Endpoint: srv.URL, Prefix: "tgsave",
	})
	if err != nil {
		t.Fatal(err)
	}
	body := strings.NewReader("payload")
	if err := b.Put(context.Background(), "chats/1/photo.jpg", body, int64(body.Len()), "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	if stub.method != http.MethodPut {
		t.Fatalf("method: %s", stub.method)
	}
	if stub.path != "/my-bucket/tgsave/chats/1/photo.jpg" {
		t.Fatalf("path: %s", stub.path)
	}
	if stub.contentType != "image/jpeg" {
		t.Fatalf("ct: %s", stub.contentType)
	}
	if string(stub.body) != "payload" {
		t.Fatalf("body: %q", stub.body)
	}
	if stub.auth != "" {
		t.Fatalf("expected no auth header for unsigned request, got %q", stub.auth)
	}
}

func TestS3_Put_Signed_HasSigV4Auth(t *testing.T) {
	stub := &stubS3{}
	srv := httptest.NewServer(stub.handler())
	defer srv.Close()
	b, err := NewS3FromConfig(config.StorageConfig{
		Name: "s3", Type: "s3",
		Bucket: "my-bucket", Region: "eu-west-1",
		Endpoint:        srv.URL,
		AccessKeyID:     "AKIDEXAMPLE",
		SecretAccessKey: "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Pin the time so the signature is reproducible.
	b.now = func() time.Time { return time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC) }

	if err := b.Put(context.Background(), "x.txt", strings.NewReader("x"), 1, "text/plain"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stub.auth, "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20250102/eu-west-1/s3/aws4_request") {
		t.Fatalf("auth header malformed: %q", stub.auth)
	}
	if !strings.Contains(stub.auth, "SignedHeaders=") || !strings.Contains(stub.auth, "Signature=") {
		t.Fatalf("auth missing parts: %q", stub.auth)
	}
	if stub.amzDate != "20250102T030405Z" {
		t.Fatalf("amz date: %s", stub.amzDate)
	}
}

func TestS3_FullKey_HandlesPrefix(t *testing.T) {
	s := &S3{prefix: "p1/p2"}
	if got := s.fullKey("/a/b.txt"); got != "p1/p2/a/b.txt" {
		t.Fatalf("got %q", got)
	}
	s2 := &S3{prefix: ""}
	if got := s2.fullKey("a.txt"); got != "a.txt" {
		t.Fatalf("got %q", got)
	}
}

func TestS3_RequestURL_VirtualHostedStyle(t *testing.T) {
	s := &S3{bucket: "mybkt", region: "us-west-2", usePathStyle: false}
	got := s.requestURL("a/b.txt")
	if got != "https://mybkt.s3.us-west-2.amazonaws.com/a/b.txt" {
		t.Fatalf("got %q", got)
	}
}

func TestS3_RequestURL_PathStyleWithEndpoint(t *testing.T) {
	s := &S3{bucket: "mybkt", endpoint: "http://minio:9000", usePathStyle: true}
	got := s.requestURL("a/b.txt")
	if got != "http://minio:9000/mybkt/a/b.txt" {
		t.Fatalf("got %q", got)
	}
}
