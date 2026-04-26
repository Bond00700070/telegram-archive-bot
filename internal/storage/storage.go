// Package storage defines the Backend interface and concrete implementations
// used by tgsave to persist downloaded media.
package storage

import (
	"context"
	"fmt"
	"io"

	"github.com/Bond00700070/tgsave/internal/config"
)

// Backend persists files identified by an opaque, slash-separated key.
//
// Implementations must be safe for concurrent use.
type Backend interface {
	Name() string
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error
}

// BuildAll constructs a Backend for every entry in cfg.
func BuildAll(cfg []config.StorageConfig) (map[string]Backend, error) {
	out := make(map[string]Backend, len(cfg))
	for _, sc := range cfg {
		b, err := build(sc)
		if err != nil {
			return nil, fmt.Errorf("storage %q: %w", sc.Name, err)
		}
		out[sc.Name] = b
	}
	return out, nil
}

func build(sc config.StorageConfig) (Backend, error) {
	switch sc.Type {
	case "local":
		return NewLocal(sc.Name, sc.Path)
	case "s3":
		return NewS3FromConfig(sc)
	case "webdav":
		return NewWebDAVFromConfig(sc)
	case "rclone":
		return NewRcloneFromConfig(sc)
	}
	return nil, fmt.Errorf("unknown type %q", sc.Type)
}
