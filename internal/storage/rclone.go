package storage

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"path"
	"strings"

	"github.com/Bond00700070/tgsave/internal/config"
)

// CommandRunner wraps an exec.Cmd so it can be replaced in tests.
type CommandRunner interface {
	Run(ctx context.Context, name string, args []string, stdin io.Reader) error
	LastArgs() []string
}

// realRunner uses os/exec.
type realRunner struct {
	last []string
}

func (r *realRunner) Run(ctx context.Context, name string, args []string, stdin io.Reader) error {
	r.last = append([]string{name}, args...)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = stdin
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (r *realRunner) LastArgs() []string { return r.last }

// Rclone backend that pipes uploads through `rclone rcat`.
type Rclone struct {
	name   string
	remote string
	prefix string
	bin    string
	runner CommandRunner
}

// NewRcloneFromConfig creates an Rclone backend.
func NewRcloneFromConfig(c config.StorageConfig) (*Rclone, error) {
	if c.Remote == "" {
		return nil, fmt.Errorf("rclone backend requires remote")
	}
	return &Rclone{
		name:   c.Name,
		remote: strings.TrimSuffix(c.Remote, ":"),
		prefix: strings.Trim(c.Path, "/"),
		bin:    "rclone",
		runner: &realRunner{},
	}, nil
}

// SetRunner replaces the command runner (used by tests).
func (r *Rclone) SetRunner(cr CommandRunner) { r.runner = cr }

// SetBinary overrides the rclone executable name (used by tests).
func (r *Rclone) SetBinary(bin string) { r.bin = bin }

func (r *Rclone) Name() string { return r.name }

func (r *Rclone) Put(ctx context.Context, key string, body io.Reader, _ int64, _ string) error {
	target := r.remote + ":" + r.fullKey(key)
	return r.runner.Run(ctx, r.bin, []string{"rcat", target}, body)
}

func (r *Rclone) fullKey(key string) string {
	parts := []string{}
	if r.prefix != "" {
		parts = append(parts, r.prefix)
	}
	parts = append(parts, strings.TrimLeft(key, "/"))
	return path.Join(parts...)
}
