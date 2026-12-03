package read_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/read"
)

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "read-*.txt")
	if err != nil {
		t.Fatalf("create temp: %v", err)
	}
	defer f.Close()        //nolint:errcheck
	f.WriteString(content) //nolint:errcheck
	return f.Name()
}

func params(path string, start, end int) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"path": path, "start_line": start, "end_line": end})
	return b
}

func paramsPath(path string) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"path": path})
	return b
}

func paramsPaths(specs ...map[string]any) json.RawMessage {
	b, _ := json.Marshal(map[string]any{"paths": specs})
	return b
}

// ── single-file tests ─────────────────────────────────────────────────────────

func TestTool_Name(t *testing.T) {
	if read.New().Name() != "read" {
		t.Error("expected name 'read'")
	}
}

func TestTool_ReadFullFile(t *testing.T) {
	path := writeTemp(t, "line1\nline2\nline3\n")
	out, err := read.New().Run(context.Background(), paramsPath(path))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, want := range []string{"1|line1", "2|line2", "3|line3"} {
		if !strings.Contains(out, want) {
			t.Errorf("output should contain %q, got:\n%s", want, out)
		}
	}
}

func TestTool_ReadLineRange(t *testing.T) {
	path := writeTemp(t, "a\nb\nc\nd\ne\n")
	out, err := read.New().Run(context.Background(), params(path, 2, 4))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.Contains(out, "1|a") {
		t.Error("line 1 should not be included")
	}
	for _, want := range []string{"2|b", "3|c", "4|d"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "5|e") {
		t.Error("line 5 should not be included")
	}
}

func TestTool_ReadFromStartOnly(t *testing.T) {
	path := writeTemp(t, "x\ny\nz\n")
	out, err := read.New().Run(context.Background(), params(path, 0, 2))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if strings.Contains(out, "3|z") {
		t.Error("line 3 should not appear")
	}
}

func TestTool_EmptyFile(t *testing.T) {
	path := writeTemp(t, "")
	out, err := read.New().Run(context.Background(), paramsPath(path))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "empty") {
		t.Errorf("expected 'empty' message for empty file, got: %q", out)
	}
}

func TestTool_NonexistentFile(t *testing.T) {
	_, err := read.New().Run(context.Background(), paramsPath("/nonexistent/path/file.txt"))
	if err == nil {
		t.Fatal("expected error for nonexistent file")
	}
}

func TestTool_MissingPath(t *testing.T) {
	_, err := read.New().Run(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("expected error for missing path")
	}
}

func TestTool_ReadWorkspaceRelativePath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "relative.txt"), []byte("workspace\n"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	ctx := tool.WithWorkspace(context.Background(), dir)
	out, err := read.New().Run(ctx, paramsPath("relative.txt"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "1|workspace") {
		t.Fatalf("output = %q", out)
	}
}

func TestTool_ReadOutputIsLimitedWithContinuation(t *testing.T) {
	var content strings.Builder
	for i := 0; i < 2100; i++ {
		content.WriteString("line\n")
	}
	path := writeTemp(t, content.String())
	out, err := read.New().Run(context.Background(), paramsPath(path))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "continue with start_line=2001") {
		t.Fatalf("missing continuation marker: %q", out[len(out)-200:])
	}
	if len(out) > 100*1024 {
		t.Fatalf("output length = %d, want <= %d", len(out), 100*1024)
	}
}

func TestTool_RejectsPathAndPathsTogether(t *testing.T) {
	raw := json.RawMessage(`{"path":"one","paths":[{"path":"two"}]}`)
	if _, err := read.New().Run(context.Background(), raw); err == nil {
		t.Fatal("Run() error = nil")
	}
}

func TestTool_SchemaIsValidJSON(t *testing.T) {
	var v any
	if err := json.Unmarshal(read.New().Schema(), &v); err != nil {
		t.Errorf("schema is not valid JSON: %v", err)
	}
}

func TestTool_SchemaHasNoTopLevelCombinators(t *testing.T) {
	var schema map[string]any
	if err := json.Unmarshal(read.New().Schema(), &schema); err != nil {
		t.Fatalf("schema: %v", err)
	}
	for _, key := range []string{"oneOf", "allOf", "anyOf"} {
		if _, ok := schema[key]; ok {
			t.Errorf("schema must not use top-level %s (Anthropic rejects it)", key)
		}
	}
}

// ── multi-file tests ──────────────────────────────────────────────────────────

func TestTool_Run_MultipleFiles(t *testing.T) {
	p1 := writeTemp(t, "alpha\nbeta\n")
	p2 := writeTemp(t, "gamma\ndelta\n")

	out, err := read.New().Run(context.Background(), paramsPaths(
		map[string]any{"path": p1},
		map[string]any{"path": p2},
	))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, want := range []string{"==> " + p1, "1|alpha", "2|beta", "==> " + p2, "1|gamma", "2|delta"} {
		if !strings.Contains(out, want) {
			t.Errorf("output should contain %q, got:\n%s", want, out)
		}
	}
}

func TestTool_Run_MultipleFilesWithLineRange(t *testing.T) {
	p1 := writeTemp(t, "a\nb\nc\nd\n")
	p2 := writeTemp(t, "x\ny\nz\n")

	out, err := read.New().Run(context.Background(), paramsPaths(
		map[string]any{"path": p1, "start_line": 2, "end_line": 3},
		map[string]any{"path": p2, "start_line": 1, "end_line": 1},
	))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if strings.Contains(out, "1|a") {
		t.Error("file1 line 1 should not be included")
	}
	for _, want := range []string{"2|b", "3|c"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "4|d") {
		t.Error("file1 line 4 should not be included")
	}
	if !strings.Contains(out, "1|x") {
		t.Errorf("file2 line 1 should be present, got:\n%s", out)
	}
	if strings.Contains(out, "2|y") {
		t.Error("file2 line 2 should not be included")
	}
}

func TestTool_Run_MultipleFilesPartialError(t *testing.T) {
	p1 := writeTemp(t, "hello\n")
	badPath := "/nonexistent/no_such_file.txt"

	out, err := read.New().Run(context.Background(), paramsPaths(
		map[string]any{"path": p1},
		map[string]any{"path": badPath},
	))
	if err != nil {
		t.Fatalf("Run should not return error for partial failures: %v", err)
	}

	if !strings.Contains(out, "1|hello") {
		t.Errorf("valid file content should be present, got:\n%s", out)
	}
	if !strings.Contains(out, "error:") {
		t.Errorf("bad file should produce inline error, got:\n%s", out)
	}
}

func TestTool_Run_SinglePathInPaths(t *testing.T) {
	p := writeTemp(t, "solo\n")
	out, err := read.New().Run(context.Background(), paramsPaths(
		map[string]any{"path": p},
	))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "1|solo") {
		t.Errorf("expected file content, got:\n%s", out)
	}
	if strings.Contains(out, "==>") {
		t.Error("single file in paths should not have header")
	}
}

func TestTool_Run_MarksPathOnReadTracker(t *testing.T) {
	path := writeTemp(t, "tracked\n")
	ctx := tool.EnsureReadTracker(context.Background())
	if _, err := read.New().Run(ctx, paramsPath(path)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if err := tool.RequireRead(ctx, path); err != nil {
		t.Fatalf("path should be marked read: %v", err)
	}
}

func TestTool_DescriptionMentionsBatching(t *testing.T) {
	desc := read.New().Description()
	for _, want := range []string{"paths", "parallel", "micro-reads", "omit both"} {
		if !strings.Contains(desc, want) {
			t.Errorf("description missing %q", want)
		}
	}
}
