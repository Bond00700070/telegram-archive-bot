package storage

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Bond00700070/tgsave/internal/config"
)

// stubWebDAVServer accepts MKCOL + PUT and stores writes in memory.
type stubWebDAVServer struct {
	mu    sync.Mutex
	files map[string][]byte
	dirs  map[string]bool
	auth  string // "user:pass" expected; empty means no auth
}

func (s *stubWebDAVServer) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.auth != "" {
			u, p, ok := r.BasicAuth()
			if !ok || u+":"+p != s.auth {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		switch r.Method {
		case "MKCOL":
			if s.dirs[r.URL.Path] {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			s.dirs[r.URL.Path] = true
			w.WriteHeader(http.StatusCreated)
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			s.files[r.URL.Path] = body
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	})
}

func TestWebDAV_RoundTrip(t *testing.T) {
	stub := &stubWebDAVServer{files: map[string][]byte{}, dirs: map[string]bool{}}
	srv := httptest.NewServer(stub.handler())
	defer srv.Close()

	b, err := NewWebDAVFromConfig(config.StorageConfig{
		Name: "wd", Type: "webdav", URL: srv.URL, Path: "/Backups",
	})
	if err != nil {
		t.Fatal(err)
	}
	body := strings.NewReader("hello dav")
	if err := b.Put(context.Background(), "chats/42/img.jpg", body, int64(body.Len()), "image/jpeg"); err != nil {
		t.Fatal(err)
	}
	got := string(stub.files["/Backups/chats/42/img.jpg"])
	if got != "hello dav" {
		t.Fatalf("got %q", got)
	}
	// MKCOL was called for each parent.
	for _, want := range []string{"/Backups/", "/Backups/chats/", "/Backups/chats/42/"} {
		if !stub.dirs[want] {
			t.Errorf("expected MKCOL on %s", want)
		}
	}
}

func TestWebDAV_BasicAuth(t *testing.T) {
	stub := &stubWebDAVServer{files: map[string][]byte{}, dirs: map[string]bool{}, auth: "alice:s3cret"}
	srv := httptest.NewServer(stub.handler())
	defer srv.Close()
	b, err := NewWebDAVFromConfig(config.StorageConfig{
		Name: "wd", Type: "webdav", URL: srv.URL, Username: "alice", Password: "s3cret",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Put(context.Background(), "x.txt", strings.NewReader("x"), 1, ""); err != nil {
		t.Fatalf("expected auth to succeed: %v", err)
	}
}

func TestWebDAV_RejectsBadAuth(t *testing.T) {
	stub := &stubWebDAVServer{files: map[string][]byte{}, dirs: map[string]bool{}, auth: "alice:s3cret"}
	srv := httptest.NewServer(stub.handler())
	defer srv.Close()
	b, err := NewWebDAVFromConfig(config.StorageConfig{
		Name: "wd", Type: "webdav", URL: srv.URL, Username: "alice", Password: "WRONG",
	})
	if err != nil {
		t.Fatal(err)
	}
	err = b.Put(context.Background(), "x.txt", strings.NewReader("x"), 1, "")
	if err == nil {
		t.Fatalf("expected 401 error")
	}
}

func TestWebDAV_PreexistingCollectionOK(t *testing.T) {
	stub := &stubWebDAVServer{
		files: map[string][]byte{},
		dirs:  map[string]bool{"/Backups/": true, "/Backups/a/": true},
	}
	srv := httptest.NewServer(stub.handler())
	defer srv.Close()
	b, _ := NewWebDAVFromConfig(config.StorageConfig{
		Name: "wd", Type: "webdav", URL: srv.URL, Path: "/Backups",
	})
	if err := b.Put(context.Background(), "a/x.txt", strings.NewReader("x"), 1, ""); err != nil {
		t.Fatalf("preexisting collection should be allowed: %v", err)
	}
}
