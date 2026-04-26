package storage

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocal_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	b, err := NewLocal("local", dir)
	if err != nil {
		t.Fatal(err)
	}
	if b.Name() != "local" {
		t.Fatalf("name: %q", b.Name())
	}
	body := strings.NewReader("hello")
	if err := b.Put(context.Background(), "sub/dir/file.txt", body, int64(body.Len()), "text/plain"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "sub/dir/file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Fatalf("got %q", got)
	}
}

func TestLocal_NeutralizesTraversal(t *testing.T) {
	dir := t.TempDir()
	b, err := NewLocal("local", dir)
	if err != nil {
		t.Fatal(err)
	}
	// safeJoin treats the key as relative and strips leading "..", so the
	// write must land under root, not above it.
	if err := b.Put(context.Background(), "../escape.txt", strings.NewReader("x"), 1, ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "escape.txt")); err != nil {
		t.Fatalf("expected file under root, got %v", err)
	}
	// Parent directory must NOT have been written to.
	parent := filepath.Dir(dir)
	if _, err := os.Stat(filepath.Join(parent, "escape.txt")); err == nil {
		t.Fatalf("file escaped root!")
	}
}

func TestLocal_OverwriteExistingFile(t *testing.T) {
	dir := t.TempDir()
	b, _ := NewLocal("local", dir)
	ctx := context.Background()
	if err := b.Put(ctx, "x.txt", strings.NewReader("first"), 5, ""); err != nil {
		t.Fatal(err)
	}
	if err := b.Put(ctx, "x.txt", strings.NewReader("second"), 6, ""); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "x.txt"))
	if string(got) != "second" {
		t.Fatalf("got %q", got)
	}
}

func TestLocal_LeadingSlashIsRelative(t *testing.T) {
	dir := t.TempDir()
	b, _ := NewLocal("local", dir)
	if err := b.Put(context.Background(), "/abs/path.txt", strings.NewReader("x"), 1, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "abs/path.txt")); err != nil {
		t.Fatalf("expected file written under root: %v", err)
	}
}
