package write_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/snapshot/cas"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/write"
)

func p(path, content string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"path": path, "content": content})
	return b
}

func ws(dir string) context.Context {
	return tool.WithWorkspace(context.Background(), dir)
}

// ── tests ─────────────────────────────────────────────────────────────────────

func TestTool_Name(t *testing.T) {
	if write.New().Name() != "write" {
		t.Error("expected name 'write'")
	}
}

func TestTool_WriteNewFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hello.txt")

	out, err := write.New().Run(ws(dir), p(path, "hello world"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, path) {
		t.Errorf("output should mention path, got: %q", out)
	}

	got, _ := os.ReadFile(path)
	if string(got) != "hello world" {
		t.Errorf("file content: want %q, got %q", "hello world", string(got))
	}
}

func TestTool_OverwriteExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file.txt")
	os.WriteFile(path, []byte("old content"), 0o644) //nolint:errcheck

	_, err := write.New().Run(ws(dir), p(path, "new content"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	got, _ := os.ReadFile(path)
	if string(got) != "new content" {
		t.Errorf("file should be overwritten, got: %q", string(got))
	}
}

func TestTool_CreatesParentDirectories(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "deep", "nested", "file.txt")

	_, err := write.New().Run(ws(dir), p(path, "content"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("file should exist: %v", err)
	}
}

func TestTool_EmptyContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "empty.txt")

	_, err := write.New().Run(ws(dir), p(path, ""))
	if err != nil {
		t.Fatalf("writing empty file should succeed: %v", err)
	}
	fi, _ := os.Stat(path)
	if fi.Size() != 0 {
		t.Error("expected empty file")
	}
}

func TestTool_MissingPath(t *testing.T) {
	_, err := write.New().Run(context.Background(), json.RawMessage(`{"content":"x"}`))
	if err == nil {
		t.Fatal("expected error for missing path")
	}
}

func TestTool_AcceptsFilenameAlias(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.py")
	raw, err := json.Marshal(map[string]string{
		"filename": path,
		"content":  "print('hi')",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if _, runErr := write.New().Run(ws(dir), raw); runErr != nil {
		t.Fatalf("Run with filename alias: %v", runErr)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "print('hi')" {
		t.Fatalf("content: got %q", got)
	}
}

func TestTool_AcceptsFilecontentAlias(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.py")
	raw, err := json.Marshal(map[string]string{
		"filename":    path,
		"filecontent": "x = 1",
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if _, runErr := write.New().Run(ws(dir), raw); runErr != nil {
		t.Fatalf("Run with filecontent alias: %v", runErr)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "x = 1" {
		t.Fatalf("content: got %q", got)
	}
}

func TestTool_InvalidPath(t *testing.T) {
	// Attempt to write to a path where a file already exists as a directory name component.
	dir := t.TempDir()
	// Create a file where we'll try to create a directory.
	blocker := filepath.Join(dir, "blocker")
	os.WriteFile(blocker, []byte("x"), 0o644) //nolint:errcheck

	_, err := write.New().Run(ws(dir), p(filepath.Join(blocker, "sub", "file.txt"), "x"))
	if err == nil {
		t.Fatal("expected error when path component is a file")
	}
}

// captureDebugLogs redirects the default slog logger to buf at debug level for
// the duration of the test and restores the previous logger afterwards.
func captureDebugLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	prev := slog.Default()
	buf := &bytes.Buffer{}
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

func TestTool_SnapshotFailureIsLoggedAndNonFatal(t *testing.T) {
	// A snapshot Manager whose workspace root differs from the target file
	// makes Capture and Record fail with ErrOutsideWorkspace. The write must
	// still succeed (best-effort snapshots), and the failures must be logged
	// rather than silently swallowed.
	store, err := cas.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open cas store: %v", err)
	}
	mgr := snapshot.New(store, snapshot.ManagerConfig{WorkspaceRoot: t.TempDir()})

	writeDir := t.TempDir()
	path := filepath.Join(writeDir, "outside.txt")
	buf := captureDebugLogs(t)
	ctx := snapshot.WithManager(tool.WithWorkspace(context.Background(), writeDir), mgr)

	if _, err := write.New().Run(ctx, p(path, "content")); err != nil {
		t.Fatalf("write should succeed despite snapshot failure: %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "content" {
		t.Errorf("file content: got %q", got)
	}

	logs := buf.String()
	if !strings.Contains(logs, "snapshot capture failed") {
		t.Errorf("expected capture failure to be logged, got: %q", logs)
	}
	if !strings.Contains(logs, "snapshot record failed") {
		t.Errorf("expected record failure to be logged, got: %q", logs)
	}
}

func TestTool_SchemaIsValidJSON(t *testing.T) {
	var v any
	if err := json.Unmarshal(write.New().Schema(), &v); err != nil {
		t.Errorf("schema is not valid JSON: %v", err)
	}
}

func TestTool_OverwriteRequiresPriorReadWhenTrackerPresent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	ctx := tool.EnsureReadTracker(ws(dir))

	_, err := write.New().Run(ctx, p(path, "new"))
	if err == nil {
		t.Fatal("expected error when overwriting unread file")
	}
	if !errors.Is(err, tool.ErrNotRead) {
		t.Errorf("error = %v, want ErrNotRead", err)
	}

	tool.MarkRead(ctx, path)
	if _, err := write.New().Run(ctx, p(path, "new")); err != nil {
		t.Fatalf("overwrite after read: %v", err)
	}
}

func TestTool_RejectsPathOutsideWorkspace(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "escape.txt")

	_, err := write.New().Run(ws(dir), p(outside, "nope"))
	if err == nil {
		t.Fatal("expected error for path outside workspace")
	}
	if !errors.Is(err, tool.ErrOutsideWorkspace) {
		t.Errorf("error = %v, want ErrOutsideWorkspace", err)
	}
}

func TestTool_CreateNewFileSkipsReadRequirement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fresh.txt")
	ctx := tool.EnsureReadTracker(ws(dir))

	if _, err := write.New().Run(ctx, p(path, "created")); err != nil {
		t.Fatalf("create new file: %v", err)
	}
}
