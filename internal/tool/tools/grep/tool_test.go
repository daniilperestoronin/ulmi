package grep

import (
	"context"
	"encoding/json"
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

func runToolErr(t *testing.T, p map[string]any) error {
	t.Helper()
	raw, _ := json.Marshal(p)
	_, err := New().Run(context.Background(), raw)
	return err
}

// seedDir builds a small project for search tests.
func seedDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	files := map[string]string{
		"main.go": `package main

import "fmt"

func main() {
	// TODO: add config
	fmt.Println("Hello, World!")
}
`,
		"internal/config.go": `package internal

// Config holds the application configuration.
type Config struct {
	Debug bool
	// TODO: add more fields
}
`,
		"internal/handler_test.go": `package internal_test

import "testing"

func TestHandler(t *testing.T) {
	// TODO: implement
}
`,
		"README.md":     "# Project\n\nSee TODO in code.\n",
		"vendor/dep.go": "package dep\n// vendored code\n",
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

func TestGrep_BasicPattern(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{"pattern": "TODO", "path": dir})

	if !strings.Contains(out, "TODO") {
		t.Errorf("expected TODO matches, got:\n%s", out)
	}
	// Should find matches in main.go and internal/config.go.
	if !strings.Contains(out, "main.go") {
		t.Errorf("expected match in main.go:\n%s", out)
	}
}

func TestGrep_CaseInsensitive(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{
		"pattern":          "todo",
		"path":             dir,
		"case_insensitive": true,
	})

	if !strings.Contains(out, "TODO") {
		t.Errorf("expected case-insensitive TODO matches, got:\n%s", out)
	}
}

func TestGrep_CaseSensitiveNoMatch(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{
		"pattern":          "todo", // lowercase, files contain uppercase TODO
		"path":             dir,
		"case_insensitive": false,
	})

	if !strings.Contains(out, "No matches") {
		t.Errorf("expected no matches for lowercase 'todo', got:\n%s", out)
	}
}

func TestGrep_IncludePattern(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{
		"pattern": "TODO",
		"path":    dir,
		"include": "*.go",
	})

	if !strings.Contains(out, "TODO") {
		t.Errorf("expected TODO in .go files:\n%s", out)
	}
	// README.md should not be included.
	if strings.Contains(out, "README.md") {
		t.Errorf("README.md should be excluded by include=*.go:\n%s", out)
	}
}

func TestGrep_ExcludePattern(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{
		"pattern": "TODO",
		"path":    dir,
		"exclude": "*_test.go",
	})

	// handler_test.go should be excluded.
	if strings.Contains(out, "handler_test.go") {
		t.Errorf("handler_test.go should be excluded:\n%s", out)
	}
	// main.go and config.go should still have matches.
	if !strings.Contains(out, "TODO") {
		t.Errorf("expected TODO in non-test files:\n%s", out)
	}
}

func TestGrep_RegexPattern(t *testing.T) {
	dir := seedDir(t)
	// Match lines starting with "func" (Go function declarations).
	out := runTool(t, map[string]any{
		"pattern": `^func\s+\w+`,
		"path":    dir,
		"include": "*.go",
	})

	if !strings.Contains(out, "func main") {
		t.Errorf("expected 'func main' match:\n%s", out)
	}
}

func TestGrep_SingleFile(t *testing.T) {
	dir := seedDir(t)
	filePath := filepath.Join(dir, "main.go")
	out := runTool(t, map[string]any{
		"pattern": "fmt",
		"path":    filePath,
	})

	if !strings.Contains(out, "fmt") {
		t.Errorf("expected fmt matches in main.go:\n%s", out)
	}
	// Result format: file:line:content.
	if !strings.Contains(out, ":") {
		t.Errorf("expected 'file:line:content' format:\n%s", out)
	}
}

func TestGrep_NoMatches(t *testing.T) {
	dir := seedDir(t)
	out := runTool(t, map[string]any{
		"pattern": "XYZNONEXISTENT123",
		"path":    dir,
	})

	if !strings.Contains(out, "No matches") {
		t.Errorf("expected 'No matches', got:\n%s", out)
	}
}

func TestGrep_MaxResults(t *testing.T) {
	dir := t.TempDir()
	// File with 50 matching lines.
	var sb strings.Builder
	for i := 0; i < 50; i++ {
		sb.WriteString("match line\n")
	}
	os.WriteFile(filepath.Join(dir, "big.txt"), []byte(sb.String()), 0o644) //nolint:errcheck

	out := runTool(t, map[string]any{
		"pattern":     "match",
		"path":        dir,
		"max_results": 10,
	})

	lines := strings.Split(strings.TrimSpace(out), "\n")
	// 10 match lines + possibly a truncation notice.
	matchLines := 0
	for _, l := range lines {
		if strings.Contains(l, "big.txt") {
			matchLines++
		}
	}
	if matchLines > 10 {
		t.Errorf("expected at most 10 matches, got %d:\n%s", matchLines, out)
	}
	if !strings.Contains(out, "capped") {
		t.Errorf("expected truncation notice:\n%s", out)
	}
}

func TestGrep_ExactLimitDoesNotClaimTruncation(t *testing.T) {
	dir := t.TempDir()
	content := strings.Repeat("match line\n", 10)
	if err := os.WriteFile(filepath.Join(dir, "exact.txt"), []byte(content), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	out := runTool(t, map[string]any{
		"pattern":     "match",
		"path":        dir,
		"max_results": 10,
	})
	if strings.Contains(out, "capped") {
		t.Fatalf("unexpected truncation marker:\n%s", out)
	}
}

func TestGrep_InvalidRegex(t *testing.T) {
	err := runToolErr(t, map[string]any{
		"pattern": "[invalid(regex",
	})
	if err == nil {
		t.Fatal("expected error for invalid regex")
	}
}

func TestGrep_MissingPattern(t *testing.T) {
	err := runToolErr(t, map[string]any{"path": "/tmp"})
	if err == nil {
		t.Fatal("expected error when pattern is missing")
	}
}

func TestGrep_InvalidJSON(t *testing.T) {
	_, err := New().Run(context.Background(), json.RawMessage(`{bad}`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestGrep_DefaultsToCurrentDir(t *testing.T) {
	// Just verify it doesn't error when path is omitted.
	raw, _ := json.Marshal(map[string]any{"pattern": "XYZNONEXISTENT"})
	out, err := New().Run(context.Background(), raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "No matches") {
		// It's fine if it does find something; we just want no crash.
		_ = out
	}
}

func TestGrep_ToolMetadata(t *testing.T) {
	tool := New()
	if tool.Name() != "grep" {
		t.Errorf("name: want 'grep', got %q", tool.Name())
	}
	desc := tool.Description()
	if desc == "" {
		t.Error("description must not be empty")
	}
	for _, want := range []string{"Example:", "file:line:content", "parallel", "`task`"} {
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
