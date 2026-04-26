package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/Bond00700070/tgsave/internal/config"
)

// WebDAV is a minimal WebDAV PUT-only client. It avoids the full WebDAV
// dependency surface (PROPFIND, locking, etc.) since tgsave only writes.
type WebDAV struct {
	name     string
	base     *url.URL
	username string
	password string
	prefix   string
	hc       *http.Client
}

// NewWebDAVFromConfig builds a WebDAV backend from cfg.
func NewWebDAVFromConfig(c config.StorageConfig) (*WebDAV, error) {
	if c.URL == "" {
		return nil, fmt.Errorf("webdav backend requires url")
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return nil, fmt.Errorf("parse url: %w", err)
	}
	prefix := strings.TrimSuffix(c.Path, "/")
	return &WebDAV{
		name:     c.Name,
		base:     u,
		username: c.Username,
		password: c.Password,
		prefix:   prefix,
		hc:       &http.Client{Timeout: 30 * time.Minute},
	}, nil
}

func (w *WebDAV) Name() string { return w.name }

// Put creates parent collections via MKCOL and writes the file via PUT.
func (w *WebDAV) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	full := w.joinKey(key)
	if err := w.ensureCollections(ctx, path.Dir(full)); err != nil {
		return fmt.Errorf("mkcol parents of %q: %w", full, err)
	}
	uri := *w.base
	uri.Path = path.Join(uri.Path, full)

	// Buffer if size unknown, otherwise stream.
	var body io.Reader = r
	if size < 0 {
		buf, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		body = bytes.NewReader(buf)
		size = int64(len(buf))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, uri.String(), body)
	if err != nil {
		return err
	}
	if size >= 0 {
		req.ContentLength = size
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	w.maybeAuth(req)
	resp, err := w.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if !isOK(resp.StatusCode) {
		return fmt.Errorf("PUT %s: %s", uri.String(), resp.Status)
	}
	return nil
}

func (w *WebDAV) joinKey(key string) string {
	parts := []string{}
	if w.prefix != "" {
		parts = append(parts, w.prefix)
	}
	parts = append(parts, strings.TrimPrefix(key, "/"))
	return path.Join(parts...)
}

func (w *WebDAV) ensureCollections(ctx context.Context, dir string) error {
	if dir == "" || dir == "." || dir == "/" {
		return nil
	}
	parts := strings.Split(strings.Trim(dir, "/"), "/")
	cur := ""
	for _, p := range parts {
		if p == "" {
			continue
		}
		cur = path.Join(cur, p)
		if err := w.mkcol(ctx, cur); err != nil {
			return err
		}
	}
	return nil
}

func (w *WebDAV) mkcol(ctx context.Context, dir string) error {
	uri := *w.base
	uri.Path = path.Join(uri.Path, dir) + "/"
	req, err := http.NewRequestWithContext(ctx, "MKCOL", uri.String(), nil)
	if err != nil {
		return err
	}
	w.maybeAuth(req)
	resp, err := w.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	// 201 Created on success, 405 if collection already exists. Both fine.
	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusMethodNotAllowed {
		return nil
	}
	return fmt.Errorf("MKCOL %s: %s", uri.String(), resp.Status)
}

func (w *WebDAV) maybeAuth(req *http.Request) {
	if w.username != "" || w.password != "" {
		req.SetBasicAuth(w.username, w.password)
	}
}

func isOK(code int) bool { return code >= 200 && code < 300 }
