package list

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

// seedDir creates a nested directory structure for tests.
//
//	dir/
//	  README.md
//	  .hidden
//	  src/
//	    main.go
//	    util.go
//	    internal/
//	      helper.go
//	  docs/
//	    guide.md
func seedDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	files := map[string]string{
		"README.md":              "# readme",
		".hidden":                "secret",
		"src/main.go":            "package main",
		"src/util.go":            "package main",
		"src/internal/helper.go": "package internal",
		"docs/guide.md":          "# guide",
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

func TestList_RecursiveDefault(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{"path": dir})

	for _, want := range []string{"README.md", "src/", "main.go", "docs/", "guide.md", "internal/"} {
		// Each item appears somewhere in the tree output.
		if !strings.Contains(out, strings.TrimSuffix(want, "/")) {
			t.Errorf("expected %q in output:\n%s", want, out)
		}
	}
}

func TestList_NonRecursive(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{"path": dir, "recursive": false})

	// Top-level items should appear.
	if !strings.Contains(out, "README.md") {
		t.Errorf("expected README.md:\n%s", out)
	}
	if !strings.Contains(out, "src") {
		t.Errorf("expected src/:\n%s", out)
	}
	// Nested items must NOT appear in non-recursive mode.
	if strings.Contains(out, "main.go") {
		t.Errorf("main.go must not appear in non-recursive listing:\n%s", out)
	}
	if strings.Contains(out, "helper.go") {
		t.Errorf("helper.go must not appear in non-recursive listing:\n%s", out)
	}
}

func TestList_MaxDepth(t *testing.T) {
	dir := seedDir(t)
	// depth=1 means we see src/ contents but not src/internal/ contents.
	out := runTool(t, map[string]any{"path": dir, "max_depth": 1})

	if !strings.Contains(out, "main.go") {
		t.Errorf("expected main.go at depth 1:\n%s", out)
	}
	// helper.go is at depth 2 (dir/src/internal/helper.go) — should NOT appear.
	if strings.Contains(out, "helper.go") {
		t.Errorf("helper.go should not appear at max_depth=1:\n%s", out)
	}
}

func TestList_HiddenFilesExcludedByDefault(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{"path": dir})

	if strings.Contains(out, ".hidden") {
		t.Errorf(".hidden should not appear by default:\n%s", out)
	}
}

func TestList_ShowHidden(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{"path": dir, "show_hidden": true})

	if !strings.Contains(out, ".hidden") {
		t.Errorf(".hidden should appear when show_hidden=true:\n%s", out)
	}
}

func TestList_CapsLargeTrees(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i <= maxEntries; i++ {
		name := filepath.Join(dir, fmt.Sprintf("file-%04d.txt", i))
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatalf("write fixture: %v", err)
		}
	}
	out := runTool(t, map[string]any{"path": dir, "recursive": false})
	if !strings.Contains(out, "tree capped at 2000 entries") {
		t.Fatalf("missing limit marker: %q", out[len(out)-120:])
	}
}

func TestList_TreeFormat(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{"path": dir})

	// Output must use tree-style connectors.
	if !strings.Contains(out, "├──") && !strings.Contains(out, "└──") {
		t.Errorf("expected tree connectors (├── or └──) in output:\n%s", out)
	}
}

func TestList_IncludesFileSizeAndMtime(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{"path": dir, "recursive": false})

	// README.md content is "# readme" (8 bytes).
	if !strings.Contains(out, "README.md  (8 bytes,") {
		t.Fatalf("expected size+mtime metadata for README.md:\n%s", out)
	}
	// Directories should not get byte metadata.
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "src/") && strings.Contains(line, "bytes") {
			t.Fatalf("directory line should not include byte size:\n%s", line)
		}
	}
}

func TestList_DirsBeforeFiles(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{"path": dir, "recursive": false})

	// Dirs should appear before files in the listing.
	docsIdx := strings.Index(out, "docs")
	srcIdx := strings.Index(out, "src")
	readmeIdx := strings.Index(out, "README.md")

	if readmeIdx == -1 || docsIdx == -1 || srcIdx == -1 {
		t.Fatalf("expected docs, src, README.md in output:\n%s", out)
	}
	if docsIdx > readmeIdx {
		t.Errorf("docs/ dir should appear before README.md (file):\n%s", out)
	}
	if srcIdx > readmeIdx {
		t.Errorf("src/ dir should appear before README.md (file):\n%s", out)
	}
}

func TestList_DefaultsToCurrentDir(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{})
	out, err := New().Run(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out == "" {
		t.Error("expected non-empty output for current directory")
	}
}

func TestList_InvalidJSON(t *testing.T) {
	_, err := New().Run(context.Background(), json.RawMessage(`{bad}`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestList_NonExistentPath(t *testing.T) {
	_, err := New().Run(context.Background(), mustMarshal(map[string]any{
		"path": "/nonexistent/path/xyz",
	}))
	if err == nil {
		t.Fatal("expected error for nonexistent path")
	}
}

func TestList_ToolMetadata(t *testing.T) {
	tool := New()
	if tool.Name() != "list" {
		t.Errorf("name: want 'list', got %q", tool.Name())
	}
	desc := tool.Description()
	if desc == "" {
		t.Error("description must not be empty")
	}
	for _, want := range []string{
		"only directory-listing",
		"recursive:false",
		"When not to use:",
		"do not use `bash ls`",
	} {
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

func mustMarshal(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
