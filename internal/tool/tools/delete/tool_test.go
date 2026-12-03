package delete_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/delete"
)

func p(path string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"path": path})
	return b
}

func ws(dir string) context.Context {
	return tool.WithWorkspace(context.Background(), dir)
}

func TestTool_Name(t *testing.T) {
	if delete.New().Name() != "delete" {
		t.Error("expected name 'delete'")
	}
}

func TestTool_DeleteFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "target.txt")
	os.WriteFile(path, []byte("data"), 0o644) //nolint:errcheck

	out, err := delete.New().Run(ws(dir), p(path))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, path) {
		t.Errorf("output should mention path, got: %q", out)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("file should no longer exist")
	}
}

func TestTool_DeleteEmptyDirectory(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "emptydir")
	os.Mkdir(dir, 0o755) //nolint:errcheck

	_, err := delete.New().Run(ws(parent), p(dir))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("directory should no longer exist")
	}
}

func TestTool_NonexistentPath(t *testing.T) {
	_, err := delete.New().Run(context.Background(), p("/nonexistent/path/file.txt"))
	if err == nil {
		t.Fatal("expected error for nonexistent path")
	}
}

func TestTool_NonEmptyDirectory(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "child.txt"), []byte("x"), 0o644) //nolint:errcheck

	_, err := delete.New().Run(ws(dir), p(dir))
	if err == nil {
		t.Fatal("expected error when deleting non-empty directory")
	}
}

func TestTool_MissingPath(t *testing.T) {
	_, err := delete.New().Run(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("expected error for missing path")
	}
}

func TestTool_DeleteWorkspaceRelativePath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "relative.txt")
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	ctx := tool.WithWorkspace(context.Background(), dir)
	if _, err := delete.New().Run(ctx, p("relative.txt")); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("deleted path still exists: %v", err)
	}
}

func TestTool_RejectsPathOutsideWorkspace(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "target.txt")
	if err := os.WriteFile(outside, []byte("data"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	_, err := delete.New().Run(ws(dir), p(outside))
	if err == nil {
		t.Fatal("expected error for path outside workspace")
	}
	if !errors.Is(err, tool.ErrOutsideWorkspace) {
		t.Errorf("error = %v, want ErrOutsideWorkspace", err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("outside file should still exist: %v", err)
	}
}

func TestTool_SchemaIsValidJSON(t *testing.T) {
	var v any
	if err := json.Unmarshal(delete.New().Schema(), &v); err != nil {
		t.Errorf("schema is not valid JSON: %v", err)
	}
}
