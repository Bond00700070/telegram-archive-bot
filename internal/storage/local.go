package storage

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Local persists files under a base directory on the local filesystem.
type Local struct {
	name string
	root string
}

// NewLocal creates a Local backend rooted at base. The directory is
// created on first write if missing.
func NewLocal(name, base string) (*Local, error) {
	if base == "" {
		return nil, fmt.Errorf("local backend requires path")
	}
	abs, err := filepath.Abs(base)
	if err != nil {
		return nil, err
	}
	return &Local{name: name, root: abs}, nil
}

func (l *Local) Name() string { return l.name }

func (l *Local) Put(ctx context.Context, key string, r io.Reader, _ int64, _ string) error {
	clean, err := safeJoin(l.root, key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(clean), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(clean), ".tgsave-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := io.Copy(tmp, r); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, clean)
}

// safeJoin joins a relative key to root, refusing path traversal.
func safeJoin(root, key string) (string, error) {
	cleanedKey := filepath.Clean("/" + key) // forces leading /
	cleanedKey = strings.TrimPrefix(cleanedKey, string(filepath.Separator))
	full := filepath.Join(root, cleanedKey)
	rel, err := filepath.Rel(root, full)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("invalid key %q (path traversal)", key)
	}
	return full, nil
}
