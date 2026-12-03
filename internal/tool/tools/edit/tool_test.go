package edit_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/edit"
)

func writeFile(t *testing.T, content string) (context.Context, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp: %v", err)
	}
	return tool.WithWorkspace(context.Background(), dir), path
}

func p(path, old, replacement string) json.RawMessage {
	b, _ := json.Marshal(map[string]string{"path": path, "old_string": old, "new_string": replacement})
	return b
}

// ── tests ─────────────────────────────────────────────────────────────────────

func TestTool_Name(t *testing.T) {
	if edit.New().Name() != "edit" {
		t.Error("expected name 'edit'")
	}
}

func TestTool_DescriptionIncludesExample(t *testing.T) {
	desc := edit.New().Description()
	for _, want := range []string{
		"Example:", "old_string:", "N|", "prefix trap",
		"old_string not found", "occurrence count",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("description missing %q", want)
		}
	}
}

func TestTool_ExactMatch(t *testing.T) {
	ctx, path := writeFile(t, "hello world\n")

	out, err := edit.New().Run(ctx, p(path, "hello", "goodbye"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	got, _ := os.ReadFile(path)
	if string(got) != "goodbye world\n" {
		t.Errorf("file content: want %q, got %q", "goodbye world\n", string(got))
	}

	// Output should contain a diff.
	if !strings.Contains(out, "- hello") {
		t.Errorf("diff should show removed line, got:\n%s", out)
	}
	if !strings.Contains(out, "+ goodbye") {
		t.Errorf("diff should show added line, got:\n%s", out)
	}
}

func TestTool_MultiLineReplacement(t *testing.T) {
	src := "func foo() {\n\treturn 1\n}\n"
	ctx, path := writeFile(t, src)

	oldStr := "func foo() {\n\treturn 1\n}"
	newStr := "func foo() {\n\treturn 42\n}"

	_, err := edit.New().Run(ctx, p(path, oldStr, newStr))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "return 42") {
		t.Errorf("expected updated content, got:\n%s", string(got))
	}
}

func TestTool_OldStringNotFound(t *testing.T) {
	ctx, path := writeFile(t, "some content\n")

	_, err := edit.New().Run(ctx, p(path, "not present", "x"))
	if err == nil {
		t.Fatal("expected error when old_string is not found")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("error should mention 'not found': %v", err)
	}
}

func TestTool_MultipleOccurrences(t *testing.T) {
	ctx, path := writeFile(t, "foo foo foo\n")

	_, err := edit.New().Run(ctx, p(path, "foo", "bar"))
	if err == nil {
		t.Fatal("expected error for multiple occurrences")
	}
	if !strings.Contains(err.Error(), "3 times") {
		t.Errorf("error should mention occurrence count: %v", err)
	}
	// File should not be modified.
	got, _ := os.ReadFile(path)
	if string(got) != "foo foo foo\n" {
		t.Error("file should not be modified on ambiguous match")
	}
}

func TestTool_NonexistentFile(t *testing.T) {
	_, err := edit.New().Run(context.Background(), p("/nonexistent/path/file.txt", "x", "y"))
	if err == nil {
		t.Fatal("expected error for nonexistent file")
	}
}

func TestTool_MissingParams(t *testing.T) {
	tests := []struct {
		name   string
		params json.RawMessage
	}{
		{"no path", json.RawMessage(`{"old_string":"x","new_string":"y"}`)},
		{"no old_string", json.RawMessage(`{"path":"/tmp/f","new_string":"y"}`)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := edit.New().Run(context.Background(), tt.params)
			if err == nil {
				t.Error("expected error for missing required param")
			}
		})
	}
}

func TestTool_SchemaIsValidJSON(t *testing.T) {
	var v any
	if err := json.Unmarshal(edit.New().Schema(), &v); err != nil {
		t.Errorf("schema is not valid JSON: %v", err)
	}
}

func TestTool_DiffContainsFilePath(t *testing.T) {
	ctx, path := writeFile(t, "alpha\nbeta\ngamma\n")
	out, err := edit.New().Run(ctx, p(path, "beta", "BETA"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, path) {
		t.Errorf("diff should contain file path, got:\n%s", out)
	}
}

func TestTool_DiffHunkHeaderUsesFileLine(t *testing.T) {
	var src strings.Builder
	for i := 0; i < 9; i++ {
		fmt.Fprintf(&src, "line-%d\n", i+1)
	}
	src.WriteString("target\n")
	ctx, path := writeFile(t, src.String())

	out, err := edit.New().Run(ctx, p(path, "target", "TARGET"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "@@ -10,1 +10,1 @@") {
		t.Errorf("expected hunk at line 10, got:\n%s", out)
	}
}

func TestTool_RejectsPathOutsideWorkspace(t *testing.T) {
	ctx, _ := writeFile(t, "inside\n")
	outside := filepath.Join(t.TempDir(), "other.txt")
	if err := os.WriteFile(outside, []byte("x\n"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	_, err := edit.New().Run(ctx, p(outside, "x", "y"))
	if err == nil {
		t.Fatal("expected error for path outside workspace")
	}
	if !errors.Is(err, tool.ErrOutsideWorkspace) {
		t.Errorf("error = %v, want ErrOutsideWorkspace", err)
	}
}

func TestTool_RequiresPriorReadWhenTrackerPresent(t *testing.T) {
	ctx, path := writeFile(t, "hello world\n")
	ctx = tool.EnsureReadTracker(ctx)

	_, err := edit.New().Run(ctx, p(path, "hello", "goodbye"))
	if err == nil {
		t.Fatal("expected error when file was not read")
	}
	if !errors.Is(err, tool.ErrNotRead) {
		t.Errorf("error = %v, want ErrNotRead", err)
	}

	tool.MarkRead(ctx, path)
	if _, err := edit.New().Run(ctx, p(path, "hello", "goodbye")); err != nil {
		t.Fatalf("edit after read: %v", err)
	}
}
