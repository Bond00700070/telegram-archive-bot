// Package downloaders shells out to yt-dlp / aria2c for non-Telegram URLs.
package downloaders

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Kind classifies a URL by which downloader should handle it.
type Kind string

const (
	KindYouTube Kind = "youtube"
	KindMagnet  Kind = "magnet"
	KindHTTP    Kind = "http"
	KindUnknown Kind = ""
)

// CommandRunner mirrors storage.CommandRunner so we can inject a fake.
type CommandRunner interface {
	Run(ctx context.Context, name string, args []string, stdin io.Reader) error
	LastArgs() []string
}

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

// Manager runs yt-dlp / aria2c based on URL kind.
type Manager struct {
	YtdlpPath string
	Aria2Path string
	WorkDir   string
	Runner    CommandRunner
}

// New returns a Manager with sensible defaults.
func New(ytdlpPath, aria2Path, workDir string) *Manager {
	if ytdlpPath == "" {
		ytdlpPath = "yt-dlp"
	}
	if aria2Path == "" {
		aria2Path = "aria2c"
	}
	if workDir == "" {
		workDir = os.TempDir()
	}
	return &Manager{YtdlpPath: ytdlpPath, Aria2Path: aria2Path, WorkDir: workDir, Runner: &realRunner{}}
}

// Detect classifies a URL or magnet link by which downloader applies.
func Detect(raw string) (Kind, string, error) {
	if strings.HasPrefix(raw, "magnet:") {
		return KindMagnet, "", nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return KindUnknown, "", err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return KindUnknown, "", fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	host := strings.ToLower(u.Host)
	if isYouTubeHost(host) {
		return KindYouTube, host, nil
	}
	return KindHTTP, host, nil
}

func isYouTubeHost(host string) bool {
	if host == "youtu.be" {
		return true
	}
	host = strings.TrimPrefix(host, "www.")
	host = strings.TrimPrefix(host, "m.")
	return host == "youtube.com" || strings.HasSuffix(host, ".youtube.com")
}

// Result describes a downloaded file ready to be uploaded.
type Result struct {
	Path string // local file path (caller is responsible for removing)
	Name string // base name without directory
}

// Download dispatches by kind and returns the local file path.
func (m *Manager) Download(ctx context.Context, raw string, kind Kind) (*Result, error) {
	if err := os.MkdirAll(m.WorkDir, 0o755); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(m.WorkDir, "tgsave-")
	if err != nil {
		return nil, err
	}
	switch kind {
	case KindYouTube:
		return m.runYtdlp(ctx, raw, dir)
	case KindMagnet, KindHTTP:
		return m.runAria2(ctx, raw, dir)
	}
	return nil, fmt.Errorf("downloaders: unsupported kind %q", kind)
}

func (m *Manager) runYtdlp(ctx context.Context, raw, dir string) (*Result, error) {
	out := filepath.Join(dir, "%(title).200B [%(id)s].%(ext)s")
	args := []string{
		"--no-playlist",
		"--no-progress",
		"--restrict-filenames",
		"-o", out,
		"-f", "bestvideo*+bestaudio/best",
		raw,
	}
	if err := m.Runner.Run(ctx, m.YtdlpPath, args, nil); err != nil {
		return nil, err
	}
	return findOnlyFile(dir)
}

func (m *Manager) runAria2(ctx context.Context, raw, dir string) (*Result, error) {
	args := []string{
		"--seed-time=0",
		"--summary-interval=0",
		"--console-log-level=warn",
		"-d", dir,
		raw,
	}
	if err := m.Runner.Run(ctx, m.Aria2Path, args, nil); err != nil {
		return nil, err
	}
	return findOnlyFile(dir)
}

// findOnlyFile returns the largest regular file under dir, recursively.
// We prefer "largest" over "newest" because aria2 may leave .aria2 control
// files behind that we want to ignore.
func findOnlyFile(dir string) (*Result, error) {
	var best string
	var bestSize int64 = -1
	err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || strings.HasSuffix(p, ".aria2") {
			return nil
		}
		if info.Size() > bestSize {
			bestSize = info.Size()
			best = p
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if best == "" {
		return nil, errors.New("downloader produced no files")
	}
	return &Result{Path: best, Name: filepath.Base(best)}, nil
}
