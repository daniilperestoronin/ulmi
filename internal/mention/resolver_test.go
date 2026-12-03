package mention_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/mention"
)

func TestResolver_TextFile(t *testing.T) {
	dir := t.TempDir()
	content := "package main\n\nfunc main() {}\n"
	filePath := filepath.Join(dir, "main.go")
	if err := os.WriteFile(filePath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	r := mention.NewResolver(dir)
	resolved, err := r.Resolve(context.Background(), []mention.Mention{
		{Path: filePath, IsDir: false},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(resolved) != 1 {
		t.Fatalf("expected 1 resolved, got %d", len(resolved))
	}
	if !strings.Contains(resolved[0].Content, "func main") {
		t.Errorf("content does not contain 'func main': %q", resolved[0].Content)
	}
}

func TestResolver_Directory(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "foo.go"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bar.go"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := mention.NewResolver(dir)
	resolved, err := r.Resolve(context.Background(), []mention.Mention{
		{Path: dir, IsDir: true},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(resolved) != 1 {
		t.Fatalf("expected 1 resolved, got %d", len(resolved))
	}
	if !resolved[0].IsDir {
		t.Error("expected IsDir=true for directory")
	}
	if !strings.Contains(resolved[0].Content, "foo.go") {
		t.Errorf("directory listing does not contain 'foo.go': %q", resolved[0].Content)
	}
}

func TestResolver_TruncatesLargeFile(t *testing.T) {
	dir := t.TempDir()
	// Write a file larger than the limit.
	const limit = 1024
	data := strings.Repeat("a", limit+100)
	filePath := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(filePath, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}

	r := mention.NewResolver(dir, mention.WithMaxFileSize(limit))
	resolved, err := r.Resolve(context.Background(), []mention.Mention{
		{Path: filePath, IsDir: false},
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(resolved) != 1 {
		t.Fatalf("expected 1 resolved, got %d", len(resolved))
	}
	if !strings.Contains(resolved[0].Content, "truncated") {
		t.Errorf("large file content should contain 'truncated', got: %q", resolved[0].Content)
	}
}

func TestResolver_NonExistentPathSkipped(t *testing.T) {
	dir := t.TempDir()
	r := mention.NewResolver(dir)
	resolved, err := r.Resolve(context.Background(), []mention.Mention{
		{Path: "/nonexistent/path.go", IsDir: false},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resolved) != 0 {
		t.Errorf("expected 0 resolved for nonexistent path, got %d", len(resolved))
	}
}

func TestResolver_Resolve_CanceledContext(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "a.go")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	r := mention.NewResolver(dir)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := r.Resolve(ctx, []mention.Mention{{Path: filePath}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Resolve cancelled ctx: %v", err)
	}
}

func TestResolver_DuplicateMentionsDeduped(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "a.go")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	r := mention.NewResolver(dir)
	resolved, err := r.Resolve(context.Background(), []mention.Mention{
		{Path: filePath},
		{Path: filePath}, // duplicate
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if len(resolved) != 1 {
		t.Errorf("expected 1 resolved (deduped), got %d", len(resolved))
	}
}
