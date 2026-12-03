package patch_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/patch"
)

func ws(dir string) context.Context {
	return tool.WithWorkspace(context.Background(), dir)
}

func testdataFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read testdata/%s: %v", name, err)
	}
	return string(b)
}

func TestApplyHunks_OverlappingHunksDoNotPanic(t *testing.T) {
	// Found by FuzzParse: a parsed but overlapping hunk used to panic in ApplyHunks.
	diff := testdataFile(t, "overlapping.diff")
	patches, err := patch.Parse(diff)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(patches) == 0 {
		t.Fatal("Parse returned no patches")
	}
	_, _, err = patch.ApplyHunks([]string{"line one", "line two", "line three"}, patches[0].Hunks, patch.DefaultFuzzFactor)
	if err == nil {
		t.Fatal("expected overlapping hunk error")
	}
}

// ── Parser tests ──────────────────────────────────────────────────────────────

func TestParse_SimplePatch(t *testing.T) {
	diff := testdataFile(t, "simple.diff")
	patches, err := patch.Parse(diff)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(patches) != 1 {
		t.Fatalf("len(patches) = %d, want 1", len(patches))
	}
	fp := patches[0]
	if fp.OldName != "hello.txt" {
		t.Errorf("OldName = %q, want %q", fp.OldName, "hello.txt")
	}
	if fp.NewName != "hello.txt" {
		t.Errorf("NewName = %q, want %q", fp.NewName, "hello.txt")
	}
	if len(fp.Hunks) != 1 {
		t.Fatalf("len(Hunks) = %d, want 1", len(fp.Hunks))
	}
	h := fp.Hunks[0]
	if h.OldStart != 1 || h.OldLines != 3 || h.NewStart != 1 || h.NewLines != 3 {
		t.Errorf("hunk range = %d,%d / %d,%d, want 1,3/1,3", h.OldStart, h.OldLines, h.NewStart, h.NewLines)
	}
	if len(h.Lines) != 4 {
		t.Errorf("len(Lines) = %d, want 4", len(h.Lines))
	}
}

func TestParse_MultiHunk(t *testing.T) {
	diff := testdataFile(t, "multi_hunk.diff")
	patches, err := patch.Parse(diff)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(patches[0].Hunks) != 2 {
		t.Errorf("hunks = %d, want 2", len(patches[0].Hunks))
	}
}

func TestParse_MultiFile(t *testing.T) {
	diff := testdataFile(t, "multi_file.diff")
	patches, err := patch.Parse(diff)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(patches) != 2 {
		t.Fatalf("len(patches) = %d, want 2", len(patches))
	}
	if patches[0].OldName != "foo.go" || patches[1].OldName != "baz.go" {
		t.Errorf("names = %q, %q", patches[0].OldName, patches[1].OldName)
	}
}

func TestParse_TestdataDiffs(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir("testdata")
	if err != nil {
		t.Fatalf("read testdata: %v", err)
	}
	n := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".diff") {
			continue
		}
		n++
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := patch.Parse(testdataFile(t, name)); err != nil {
				t.Fatalf("Parse testdata/%s: %v", name, err)
			}
		})
	}
	if n == 0 {
		t.Fatal("testdata has no .diff fixtures")
	}
}

func TestApply_TestdataHello(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "hello.txt")
	must(t, os.WriteFile(path, []byte(testdataFile(t, "hello.txt")), 0o644))
	patches, err := patch.Parse(testdataFile(t, "simple.diff"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	patches[0].OldName = path
	patches[0].NewName = path
	if _, err := patch.ApplyFilePatch(patches[0], path, patch.DefaultFuzzFactor); err != nil {
		t.Fatalf("ApplyFilePatch: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	want := "line one\nline TWO\nline three\n"
	if string(got) != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestParse_GitDiff_WithTimestamps(t *testing.T) {
	diff := "--- a/main.go\t2024-01-01 12:00:00 +0000\n" +
		"+++ b/main.go\t2024-01-01 12:00:01 +0000\n" +
		"@@ -1,2 +1,2 @@\n" +
		"-old\n" +
		"+new\n" +
		" ctx\n"
	patches, err := patch.Parse(diff)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if patches[0].OldName != "main.go" {
		t.Errorf("OldName = %q, want main.go", patches[0].OldName)
	}
}

func TestParse_NewFile(t *testing.T) {
	diff := `--- /dev/null
+++ b/newfile.txt
@@ -0,0 +1,2 @@
+line one
+line two
`
	patches, err := patch.Parse(diff)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !patches[0].IsCreation() {
		t.Error("expected IsCreation() == true")
	}
	if patches[0].NewName != "newfile.txt" {
		t.Errorf("NewName = %q, want newfile.txt", patches[0].NewName)
	}
}

func TestParse_DeletedFile(t *testing.T) {
	diff := `--- a/old.txt
+++ /dev/null
@@ -1,2 +0,0 @@
-line one
-line two
`
	patches, err := patch.Parse(diff)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !patches[0].IsDeletion() {
		t.Error("expected IsDeletion() == true")
	}
}

func TestParse_NoDiff(t *testing.T) {
	_, err := patch.Parse("not a diff at all\n")
	if err == nil {
		t.Error("expected error for non-diff input")
	}
}

func TestParse_CRLF(t *testing.T) {
	diff := "--- a/win.txt\r\n+++ b/win.txt\r\n@@ -1 +1 @@\r\n-old\r\n+new\r\n"
	patches, err := patch.Parse(diff)
	if err != nil {
		t.Fatalf("Parse CRLF: %v", err)
	}
	if len(patches) != 1 || len(patches[0].Hunks) != 1 {
		t.Error("CRLF diff not parsed correctly")
	}
}

// ── ApplyHunks unit tests ─────────────────────────────────────────────────────

func TestApplyHunks_AddLine(t *testing.T) {
	src := lines("a", "b", "c")
	diff := `--- a/f
+++ b/f
@@ -2,1 +2,2 @@
 b
+b2
`
	fp := mustParse(t, diff)
	result, _, err := patch.ApplyHunks(src, fp.Hunks, 0)
	if err != nil {
		t.Fatalf("ApplyHunks: %v", err)
	}
	want := lines("a", "b", "b2", "c")
	if !equalLines(result, want) {
		t.Errorf("result = %v, want %v", result, want)
	}
}

func TestApplyHunks_RemoveLine(t *testing.T) {
	src := lines("a", "b", "c", "d")
	diff := `--- a/f
+++ b/f
@@ -2,1 +2,0 @@
-b
`
	fp := mustParse(t, diff)
	result, _, err := patch.ApplyHunks(src, fp.Hunks, 0)
	if err != nil {
		t.Fatalf("ApplyHunks: %v", err)
	}
	want := lines("a", "c", "d")
	if !equalLines(result, want) {
		t.Errorf("result = %v, want %v", result, want)
	}
}

func TestApplyHunks_ReplaceLine(t *testing.T) {
	src := lines("foo", "bar", "baz")
	diff := `--- a/f
+++ b/f
@@ -2,1 +2,1 @@
-bar
+BAR
`
	fp := mustParse(t, diff)
	result, _, err := patch.ApplyHunks(src, fp.Hunks, 0)
	if err != nil {
		t.Fatalf("ApplyHunks: %v", err)
	}
	want := lines("foo", "BAR", "baz")
	if !equalLines(result, want) {
		t.Errorf("result = %v, want %v", result, want)
	}
}

func TestApplyHunks_MultiHunk(t *testing.T) {
	src := lines("a", "old1", "c", "d", "old2", "f")
	diff := `--- a/f
+++ b/f
@@ -2,1 +2,1 @@
-old1
+new1
@@ -5,1 +5,1 @@
-old2
+new2
`
	fp := mustParse(t, diff)
	result, _, err := patch.ApplyHunks(src, fp.Hunks, 0)
	if err != nil {
		t.Fatalf("ApplyHunks: %v", err)
	}
	want := lines("a", "new1", "c", "d", "new2", "f")
	if !equalLines(result, want) {
		t.Errorf("result = %v, want %v", result, want)
	}
}

func TestApplyHunks_FuzzMatch(t *testing.T) {
	// The hunk says the change is at line 5 but actual is at line 7 (delta=2).
	// With fuzz=2 it should still apply.
	src := lines("pad1", "pad2", "a", "b", "TARGET", "c", "d")
	h := patch.Hunk{
		OldStart: 3, OldLines: 1, // declared position: line 3
		NewStart: 3, NewLines: 1,
		Lines: []patch.HunkLine{
			{Kind: patch.LineRemove, Text: "TARGET"},
			{Kind: patch.LineAdd, Text: "REPLACED"},
		},
	}
	result, fuzz, err := patch.ApplyHunks(src, []patch.Hunk{h}, 2)
	if err != nil {
		t.Fatalf("ApplyHunks fuzz: %v", err)
	}
	if fuzz == 0 {
		t.Error("expected non-zero fuzz usage")
	}
	found := false
	for _, l := range result {
		if l == "REPLACED" {
			found = true
		}
	}
	if !found {
		t.Errorf("REPLACED not found in result: %v", result)
	}
}

func TestApplyHunks_Reject(t *testing.T) {
	src := lines("a", "b", "c")
	diff := `--- a/f
+++ b/f
@@ -1,1 +1,1 @@
-NOTHERE
+something
`
	fp := mustParse(t, diff)
	_, _, err := patch.ApplyHunks(src, fp.Hunks, 0)
	if err == nil {
		t.Error("expected error for unmatched hunk")
	}
}

func TestApplyHunks_EmptySource_InsertionOnly(t *testing.T) {
	// Patch that only adds lines to an empty file.
	src := []string{}
	diff := `--- /dev/null
+++ b/new.txt
@@ -0,0 +1,2 @@
+line one
+line two
`
	fp := mustParse(t, diff)
	result, _, err := patch.ApplyHunks(src, fp.Hunks, 0)
	if err != nil {
		t.Fatalf("ApplyHunks empty source: %v", err)
	}
	want := lines("line one", "line two")
	if !equalLines(result, want) {
		t.Errorf("result = %v, want %v", result, want)
	}
}

// ── File-level apply tests ────────────────────────────────────────────────────

func TestApplyFilePatch_Modify(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hello.txt")
	must(t, os.WriteFile(path, []byte("foo\nbar\nbaz\n"), 0o644))

	diff := fmt.Sprintf("--- a/%s\n+++ b/%s\n@@ -2,1 +2,1 @@\n-bar\n+BAR\n", path, path)
	patches, err := patch.Parse(diff)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	patches[0].OldName = path
	patches[0].NewName = path

	res, err := patch.ApplyFilePatch(patches[0], path, DefaultFuzz())
	if err != nil {
		t.Fatalf("ApplyFilePatch: %v", err)
	}
	if res.HunksApplied != 1 {
		t.Errorf("HunksApplied = %d, want 1", res.HunksApplied)
	}
	got, _ := os.ReadFile(path)
	want := "foo\nBAR\nbaz\n"
	if string(got) != want {
		t.Errorf("file = %q, want %q", string(got), want)
	}
}

func TestApplyFilePatch_Create(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "newfile.txt")

	diff := "--- /dev/null\n+++ b/newfile.txt\n@@ -0,0 +1,2 @@\n+hello\n+world\n"
	patches, err := patch.Parse(diff)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	patches[0].NewName = path

	_, err = patch.ApplyFilePatch(patches[0], path, DefaultFuzz())
	if err != nil {
		t.Fatalf("ApplyFilePatch create: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(got), "hello") {
		t.Errorf("created file missing content: %q", string(got))
	}
}

func TestApplyFilePatch_Delete(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "gone.txt")
	must(t, os.WriteFile(path, []byte("content\n"), 0o644))

	diff := fmt.Sprintf("--- a/%[1]s\n+++ /dev/null\n@@ -1,1 +0,0 @@\n-content\n", path)
	patches, err := patch.Parse(diff)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	patches[0].OldName = path

	_, err = patch.ApplyFilePatch(patches[0], path, DefaultFuzz())
	if err != nil {
		t.Fatalf("ApplyFilePatch delete: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("expected file to be deleted")
	}
}

// ── Tool tests ────────────────────────────────────────────────────────────────

func TestTool_Name(t *testing.T) {
	tl := patch.New()
	if tl.Name() != "patch" {
		t.Errorf("Name() = %q, want %q", tl.Name(), "patch")
	}
}

func TestTool_Schema_Valid(t *testing.T) {
	tl := patch.New()
	var m map[string]any
	if err := json.Unmarshal(tl.Schema(), &m); err != nil {
		t.Errorf("Schema() is not valid JSON: %v", err)
	}
}

func TestTool_Run_BasicPatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "target.txt")
	must(t, os.WriteFile(path, []byte("hello\nworld\n"), 0o644))

	diff := fmt.Sprintf("--- a/%[1]s\n+++ b/%[1]s\n@@ -2,1 +2,1 @@\n-world\n+WORLD\n", path)
	params, _ := json.Marshal(map[string]any{"patch": diff, "path": path})

	tl := patch.New()
	result, err := tl.Run(ws(dir), params)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(result, "Patched") {
		t.Errorf("result = %q, want 'Patched'", result)
	}
	got, _ := os.ReadFile(path)
	if string(got) != "hello\nWORLD\n" {
		t.Errorf("file = %q, want 'hello\\nWORLD\\n'", string(got))
	}
}

func TestTool_Run_RejectsPathOutsideWorkspace(t *testing.T) {
	ctx := tool.WithWorkspace(context.Background(), t.TempDir())
	outside := filepath.Join(t.TempDir(), "escape.txt")
	if err := os.WriteFile(outside, []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	escapeDiff := fmt.Sprintf("--- a/%[1]s\n+++ b/%[1]s\n@@ -2,1 +2,1 @@\n-world\n+WORLD\n", outside)
	escapeParams, _ := json.Marshal(map[string]any{"patch": escapeDiff, "path": outside})
	if _, err := patch.New().Run(ctx, escapeParams); err == nil {
		t.Fatal("expected error for path outside workspace")
	}
}

func TestTool_Run_ResolvesHeaderPathFromWorkspace(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(path, []byte("old\n"), 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	diff := "--- a/target.txt\n+++ b/target.txt\n@@ -1 +1 @@\n-old\n+new\n"
	params, _ := json.Marshal(map[string]any{"patch": diff})
	ctx := tool.WithWorkspace(context.Background(), dir)
	if _, err := patch.New().Run(ctx, params); err != nil {
		t.Fatalf("Run: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read result: %v", err)
	}
	if string(got) != "new\n" {
		t.Fatalf("result = %q", got)
	}
}

func TestTool_Run_MissingPatch(t *testing.T) {
	tl := patch.New()
	params, _ := json.Marshal(map[string]string{"patch": ""})
	_, err := tl.Run(context.Background(), params)
	if err == nil {
		t.Error("expected error for empty patch field")
	}
}

func TestTool_Run_BadJSON(t *testing.T) {
	tl := patch.New()
	_, err := tl.Run(context.Background(), json.RawMessage(`{bad json}`))
	if err == nil {
		t.Error("expected error for invalid JSON params")
	}
}

func TestTool_Run_InvalidFuzz(t *testing.T) {
	tl := patch.New()
	fuzz := -1
	params, _ := json.Marshal(map[string]any{"patch": "--- a\n+++ b\n", "fuzz": fuzz})
	_, err := tl.Run(context.Background(), params)
	if err == nil {
		t.Error("expected error for negative fuzz")
	}
}

func TestTool_Run_MultiFile(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "f1.txt")
	f2 := filepath.Join(dir, "f2.txt")
	must(t, os.WriteFile(f1, []byte("alpha\nbeta\n"), 0o644))
	must(t, os.WriteFile(f2, []byte("gamma\ndelta\n"), 0o644))

	diff := fmt.Sprintf(
		"--- a/%[1]s\n+++ b/%[1]s\n@@ -1,1 +1,1 @@\n-alpha\n+ALPHA\n"+
			"--- a/%[2]s\n+++ b/%[2]s\n@@ -1,1 +1,1 @@\n-gamma\n+GAMMA\n",
		f1, f2,
	)
	params, _ := json.Marshal(map[string]any{"patch": diff})

	tl := patch.New()
	result, err := tl.Run(ws(dir), params)
	if err != nil {
		t.Fatalf("Run multi-file: %v", err)
	}
	_ = result

	got1, _ := os.ReadFile(f1)
	if !strings.Contains(string(got1), "ALPHA") {
		t.Errorf("f1 = %q, expected ALPHA", string(got1))
	}
	got2, _ := os.ReadFile(f2)
	if !strings.Contains(string(got2), "GAMMA") {
		t.Errorf("f2 = %q, expected GAMMA", string(got2))
	}
}

func TestTool_Run_HunkReject(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "target.txt")
	must(t, os.WriteFile(path, []byte("aaa\nbbb\nccc\n"), 0o644))

	diff := fmt.Sprintf("--- a/%[1]s\n+++ b/%[1]s\n@@ -1,1 +1,1 @@\n-NOTINFILE\n+xxx\n", path)
	params, _ := json.Marshal(map[string]any{"patch": diff, "path": path, "fuzz": 0})

	tl := patch.New()
	_, err := tl.Run(ws(dir), params)
	if err == nil {
		t.Error("expected error when hunk cannot be matched")
	}
}

// ── E2E test: generate diff with os/exec → apply → verify ────────────────────

func TestE2E_DiffAndApply(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join(dir, "src.txt")
	modified := filepath.Join(dir, "src_new.txt")

	originalContent := "package main\n\nfunc greet(name string) string {\n\treturn \"Hello, \" + name\n}\n"
	modifiedContent := "package main\n\nfunc greet(name string) string {\n\treturn \"Hi, \" + name + \"!\"\n}\n"

	must(t, os.WriteFile(original, []byte(originalContent), 0o644))
	must(t, os.WriteFile(modified, []byte(modifiedContent), 0o644))

	// Build a unified diff manually (avoids requiring external diff binary in CI).
	diff := fmt.Sprintf(
		"--- a/%[1]s\n+++ b/%[1]s\n@@ -4,1 +4,1 @@\n-\treturn \"Hello, \" + name\n+\treturn \"Hi, \" + name + \"!\"\n",
		original,
	)

	// Apply via the Tool.
	params, _ := json.Marshal(map[string]any{"patch": diff, "path": original})
	tl := patch.New()
	result, err := tl.Run(ws(dir), params)
	if err != nil {
		t.Fatalf("E2E apply: %v", err)
	}
	if !strings.Contains(result, "Patched") {
		t.Errorf("unexpected result: %q", result)
	}

	got, err := os.ReadFile(original)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != modifiedContent {
		t.Errorf("patched content:\n%s\nwant:\n%s", got, modifiedContent)
	}
	t.Logf("E2E patch result: %s", result)
}

func TestE2E_MultiHunkPatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "code.go")

	original := strings.Join([]string{
		"package main",
		"",
		"import \"fmt\"",
		"",
		"const greeting = \"hello\"",
		"",
		"func main() {",
		"\tfmt.Println(greeting)",
		"}",
	}, "\n") + "\n"

	must(t, os.WriteFile(path, []byte(original), 0o644))

	diff := fmt.Sprintf(
		"--- a/%[1]s\n+++ b/%[1]s\n"+
			"@@ -5,1 +5,1 @@\n"+
			"-const greeting = \"hello\"\n"+
			"+const greeting = \"world\"\n"+
			"@@ -8,1 +8,1 @@\n"+
			"-\tfmt.Println(greeting)\n"+
			"+\tfmt.Printf(\"%%s!\\n\", greeting)\n",
		path,
	)

	params, _ := json.Marshal(map[string]any{"patch": diff, "path": path})
	tl := patch.New()
	result, err := tl.Run(ws(dir), params)
	if err != nil {
		t.Fatalf("E2E multi-hunk: %v", err)
	}

	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), `"world"`) {
		t.Errorf("expected 'world' in patched file, got:\n%s", got)
	}
	if !strings.Contains(string(got), "Printf") {
		t.Errorf("expected 'Printf' in patched file, got:\n%s", got)
	}
	t.Logf("E2E multi-hunk result: %s", result)
}

func TestE2E_CreateAndDeleteFile(t *testing.T) {
	dir := t.TempDir()
	newFile := filepath.Join(dir, "created.txt")

	// Create via patch.
	createDiff := fmt.Sprintf(
		"--- /dev/null\n+++ b/%s\n@@ -0,0 +1,3 @@\n+first\n+second\n+third\n",
		newFile,
	)
	params, _ := json.Marshal(map[string]any{"patch": createDiff})
	tl := patch.New()
	_, err := tl.Run(ws(dir), params)
	if err != nil {
		t.Fatalf("create via patch: %v", err)
	}
	got, err := os.ReadFile(newFile)
	if err != nil {
		t.Fatalf("file not created: %v", err)
	}
	if !strings.Contains(string(got), "first") {
		t.Errorf("created file missing content: %q", string(got))
	}

	// Delete via patch.
	deleteDiff := fmt.Sprintf(
		"--- a/%[1]s\n+++ /dev/null\n@@ -1,3 +0,0 @@\n-first\n-second\n-third\n",
		newFile,
	)
	params, _ = json.Marshal(map[string]any{"patch": deleteDiff})
	_, err = tl.Run(ws(dir), params)
	if err != nil {
		t.Fatalf("delete via patch: %v", err)
	}
	if _, err := os.Stat(newFile); !os.IsNotExist(err) {
		t.Error("expected file to be deleted")
	}
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func lines(s ...string) []string { return s }

func equalLines(a, b []string) bool {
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

func mustParse(t *testing.T, diff string) patch.FilePatch {
	t.Helper()
	patches, err := patch.Parse(diff)
	if err != nil {
		t.Fatalf("mustParse: %v", err)
	}
	if len(patches) == 0 {
		t.Fatal("mustParse: no patches found")
	}
	return patches[0]
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

// DefaultFuzz returns the package's default fuzz factor.
func DefaultFuzz() int { return patch.DefaultFuzzFactor }
