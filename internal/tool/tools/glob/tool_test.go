package glob

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func runTool(t *testing.T, p map[string]any) string {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	out, err := New().Run(context.Background(), raw)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	return out
}

func runToolErr(t *testing.T, p map[string]any) error {
	t.Helper()
	raw, _ := json.Marshal(p)
	_, err := New().Run(context.Background(), raw)
	return err
}

// seedDir creates a temp dir with a small file tree for tests.
//
//	dir/
//	  main.go
//	  go.mod
//	  internal/
//	    cli/app.go
//	    tool/tool.go
//	  vendor/
//	    lib.go
//	  README.md
func seedDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	files := map[string]string{
		"main.go":               "package main",
		"go.mod":                "module test",
		"internal/cli/app.go":   "package cli",
		"internal/tool/tool.go": "package tool",
		"vendor/lib.go":         "package lib",
		"README.md":             "# readme",
	}
	for rel, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestGlob_SimpleExtension(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{"pattern": "*.go", "base_dir": dir})

	if !strings.Contains(out, "main.go") {
		t.Errorf("expected main.go, got:\n%s", out)
	}
	// Simple *.go should not match deeply nested files when used without **
	// — it matches filenames directly. Both behaviours are acceptable;
	// here we just check at least main.go appears.
}

func TestGlob_DoubleStarRecursive(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{"pattern": "**/*.go", "base_dir": dir})

	for _, want := range []string{"main.go", "internal/cli/app.go", "internal/tool/tool.go", "vendor/lib.go"} {
		if !strings.Contains(out, filepath.FromSlash(want)) {
			t.Errorf("expected %q in output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "README.md") {
		t.Errorf("README.md should not match **/*.go:\n%s", out)
	}
}

func TestGlob_NoMatches(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{"pattern": "**/*.ts", "base_dir": dir})

	if !strings.Contains(out, "No files matched") {
		t.Errorf("expected 'No files matched', got:\n%s", out)
	}
}

func TestGlob_CapsLargeResultSet(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i <= maxResults; i++ {
		name := filepath.Join(dir, fmt.Sprintf("file-%04d.go", i))
		if err := os.WriteFile(name, []byte("package sample"), 0o644); err != nil {
			t.Fatalf("write fixture: %v", err)
		}
	}
	out := runTool(t, map[string]any{"pattern": "*.go", "base_dir": dir})
	if !strings.Contains(out, "results capped at 1000 paths") {
		t.Fatalf("missing truncation marker: %q", out[len(out)-120:])
	}
}

func TestGlob_DefaultsToCurrentDir(t *testing.T) {
	// Just verify it doesn't error out when base_dir is omitted.
	raw, _ := json.Marshal(map[string]any{"pattern": "*.go"})
	out, err := New().Run(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	_ = out // may or may not find files in cwd
}

func TestGlob_ResolvesRelativeBaseDirFromWorkspace(t *testing.T) {
	dir := seedDir(t)
	raw, _ := json.Marshal(map[string]any{
		"pattern":  "*.go",
		"base_dir": "internal/cli",
	})
	ctx := tool.WithWorkspace(context.Background(), dir)
	out, err := New().Run(ctx, raw)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "app.go") {
		t.Fatalf("output = %q", out)
	}
}

func TestGlob_MissingPattern(t *testing.T) {
	err := runToolErr(t, map[string]any{"base_dir": "/tmp"})
	if err == nil {
		t.Fatal("expected error for missing pattern")
	}
}

func TestGlob_InvalidJSON(t *testing.T) {
	_, err := New().Run(context.Background(), json.RawMessage(`{bad}`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestGlob_SpecificFilename(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{"pattern": "**/go.mod", "base_dir": dir})

	if !strings.Contains(out, "go.mod") {
		t.Errorf("expected go.mod in output:\n%s", out)
	}
}

func TestGlob_NestedDirectory(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{"pattern": "internal/**/*.go", "base_dir": dir})

	if !strings.Contains(out, filepath.FromSlash("internal/cli/app.go")) {
		t.Errorf("expected internal/cli/app.go:\n%s", out)
	}
	if !strings.Contains(out, filepath.FromSlash("internal/tool/tool.go")) {
		t.Errorf("expected internal/tool/tool.go:\n%s", out)
	}
	// vendor/lib.go must NOT match internal/**/*.go
	if strings.Contains(out, "vendor") {
		t.Errorf("vendor must not match internal/**/*.go:\n%s", out)
	}
}

func TestGlob_ToolMetadata(t *testing.T) {
	tool := New()
	if tool.Name() != "glob" {
		t.Errorf("name: want 'glob', got %q", tool.Name())
	}
	desc := tool.Description()
	if desc == "" {
		t.Error("description must not be empty")
	}
	for _, want := range []string{"Example:", "**/*.go", "*.go", "parallel", "`task`"} {
		if !strings.Contains(desc, want) {
			t.Errorf("description missing %q", want)
		}
	}
	var schema map[string]any
	if err := json.Unmarshal(tool.Schema(), &schema); err != nil {
		t.Fatalf("invalid schema JSON: %v", err)
	}
	if schema["type"] != "object" {
		t.Errorf("schema root type must be 'object', got %q", schema["type"])
	}
}
