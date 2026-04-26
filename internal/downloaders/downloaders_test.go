package downloaders

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

type fakeRunner struct {
	mu       sync.Mutex
	cmds     [][]string
	createIn string
	body     []byte
	err      error
}

func (f *fakeRunner) Run(_ context.Context, name string, args []string, _ io.Reader) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cmds = append(f.cmds, append([]string{name}, args...))
	if f.err != nil {
		return f.err
	}
	if f.createIn != "" {
		_ = os.WriteFile(filepath.Join(f.createIn, "out.bin"), f.body, 0o644)
	}
	return nil
}

func (f *fakeRunner) LastArgs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.cmds) == 0 {
		return nil
	}
	return f.cmds[len(f.cmds)-1]
}

func TestDetect(t *testing.T) {
	cases := []struct {
		in       string
		wantKind Kind
		wantHost string
	}{
		{"https://www.youtube.com/watch?v=abc", KindYouTube, "www.youtube.com"},
		{"https://youtu.be/abc", KindYouTube, "youtu.be"},
		{"https://m.youtube.com/watch?v=abc", KindYouTube, "m.youtube.com"},
		{"https://example.com/video.mp4", KindHTTP, "example.com"},
		{"magnet:?xt=urn:btih:abc", KindMagnet, ""},
	}
	for _, c := range cases {
		k, host, err := Detect(c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		if k != c.wantKind {
			t.Fatalf("%s: kind got %q want %q", c.in, k, c.wantKind)
		}
		if host != c.wantHost {
			t.Fatalf("%s: host got %q want %q", c.in, host, c.wantHost)
		}
	}
}

func TestDetect_RejectsNonHTTPScheme(t *testing.T) {
	_, _, err := Detect("ftp://example.com/x")
	if err == nil {
		t.Fatalf("expected error for ftp scheme")
	}
}

func TestManager_RunYtdlp_BuildsCorrectArgv(t *testing.T) {
	dir := t.TempDir()
	fr := &fakeRunner{body: []byte("video data")}
	m := &Manager{YtdlpPath: "yt-dlp", Aria2Path: "aria2c", WorkDir: dir, Runner: fr}
	fr.createIn = "" // path determined per-call below
	// Use a hook to capture the temp dir aria2/ytdlp would write into.
	origFind := findOnlyFile
	_ = origFind
	// Call download; we assert on argv even though the temp output file isn't
	// created (we set createIn after observing the args).
	// Wire createIn lazily by switching to a custom runner.
	fr2 := &captureRunner{body: []byte("video data")}
	m.Runner = fr2

	r, err := m.Download(context.Background(), "https://www.youtube.com/watch?v=abc", KindYouTube)
	if err != nil {
		t.Fatalf("download: %v", err)
	}
	if r.Name != "out.bin" {
		t.Fatalf("name: %q", r.Name)
	}
	got := fr2.cmd
	if got[0] != "yt-dlp" {
		t.Fatalf("bin: %q", got[0])
	}
	if !contains(got, "--no-playlist") || !contains(got, "--restrict-filenames") {
		t.Fatalf("argv missing flags: %v", got)
	}
	if got[len(got)-1] != "https://www.youtube.com/watch?v=abc" {
		t.Fatalf("url not last: %v", got)
	}
}

func TestManager_RunAria2_HandlesMagnetAndHTTP(t *testing.T) {
	dir := t.TempDir()
	fr := &captureRunner{body: []byte("blob")}
	m := &Manager{YtdlpPath: "yt-dlp", Aria2Path: "aria2c", WorkDir: dir, Runner: fr}

	if _, err := m.Download(context.Background(), "magnet:?xt=urn:btih:deadbeef", KindMagnet); err != nil {
		t.Fatal(err)
	}
	if fr.cmd[0] != "aria2c" {
		t.Fatalf("bin: %q", fr.cmd[0])
	}
	if !contains(fr.cmd, "--seed-time=0") {
		t.Fatalf("missing seed-time: %v", fr.cmd)
	}

	fr2 := &captureRunner{body: []byte("blob")}
	m.Runner = fr2
	if _, err := m.Download(context.Background(), "https://example.com/file.iso", KindHTTP); err != nil {
		t.Fatal(err)
	}
	if fr2.cmd[0] != "aria2c" {
		t.Fatalf("bin: %q", fr2.cmd[0])
	}
}

// captureRunner records the last argv and writes a fake output file into the
// `-d <dir>` argument so findOnlyFile finds something.
type captureRunner struct {
	cmd  []string
	body []byte
}

func (c *captureRunner) Run(_ context.Context, name string, args []string, _ io.Reader) error {
	c.cmd = append([]string{name}, args...)
	// Find the directory: yt-dlp uses -o <pattern>; aria2 uses -d <dir>.
	for i, a := range args {
		if a == "-d" && i+1 < len(args) {
			_ = os.WriteFile(filepath.Join(args[i+1], "out.bin"), c.body, 0o644)
			return nil
		}
		if a == "-o" && i+1 < len(args) {
			d := filepath.Dir(args[i+1])
			_ = os.WriteFile(filepath.Join(d, "out.bin"), c.body, 0o644)
			return nil
		}
	}
	return nil
}

func (c *captureRunner) LastArgs() []string { return c.cmd }

func contains(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}
