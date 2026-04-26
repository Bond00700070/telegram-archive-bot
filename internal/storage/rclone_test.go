package storage

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/Bond00700070/tgsave/internal/config"
)

type fakeRunner struct {
	mu    sync.Mutex
	cmds  [][]string
	stdin []string
	err   error
}

func (f *fakeRunner) Run(_ context.Context, name string, args []string, stdin io.Reader) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cmds = append(f.cmds, append([]string{name}, args...))
	if stdin != nil {
		b, _ := io.ReadAll(stdin)
		f.stdin = append(f.stdin, string(b))
	} else {
		f.stdin = append(f.stdin, "")
	}
	return f.err
}

func (f *fakeRunner) LastArgs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.cmds) == 0 {
		return nil
	}
	return f.cmds[len(f.cmds)-1]
}

func TestRclone_PutBuildsCorrectArgvAndStdin(t *testing.T) {
	r, err := NewRcloneFromConfig(config.StorageConfig{
		Name: "gd", Type: "rclone", Remote: "gdrive", Path: "/Telegram",
	})
	if err != nil {
		t.Fatal(err)
	}
	fr := &fakeRunner{}
	r.SetRunner(fr)
	if err := r.Put(context.Background(), "chats/42/x.txt", strings.NewReader("hello"), 5, ""); err != nil {
		t.Fatal(err)
	}
	want := []string{"rclone", "rcat", "gdrive:Telegram/chats/42/x.txt"}
	if got := fr.LastArgs(); !equal(got, want) {
		t.Fatalf("argv mismatch: got %v want %v", got, want)
	}
	if fr.stdin[0] != "hello" {
		t.Fatalf("stdin: %q", fr.stdin[0])
	}
}

func TestRclone_NoPrefix(t *testing.T) {
	r, _ := NewRcloneFromConfig(config.StorageConfig{
		Name: "gd", Type: "rclone", Remote: "gdrive",
	})
	fr := &fakeRunner{}
	r.SetRunner(fr)
	_ = r.Put(context.Background(), "x", strings.NewReader(""), 0, "")
	if got := fr.LastArgs(); got[2] != "gdrive:x" {
		t.Fatalf("got %v", got)
	}
}

func TestRclone_RequiresRemote(t *testing.T) {
	_, err := NewRcloneFromConfig(config.StorageConfig{Name: "gd", Type: "rclone"})
	if err == nil {
		t.Fatalf("expected error for missing remote")
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
