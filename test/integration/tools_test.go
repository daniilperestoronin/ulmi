// Package integration contains cross-package workflow tests.
//
// This file tests agent file-operation workflows using real tool
// implementations on a real file system. No LLM, CLI binary, or Ollama
// connection is required: the tests drive the tool registry directly,
// exercising exactly the sequence an agent would follow when asked to
// "work with files in a directory".
//
// Tested workflow:
//  1. read    — read an existing seed file from the temp directory
//  2. write   — create a new file with specific content
//  3. edit    — append content to the file (replace the last line marker)
//  4. edit    — remove a section from the file
//  5. delete  — delete the file from the directory
package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/builtin"
)

// ── helpers ───────────────────────────────────────────────────────────────────

// toolsRegistry builds the same static built-in registry as the CLI.
func toolsRegistry() *tool.Registry {
	return builtin.NewRegistry(nil)
}

func requireUnixShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("bash tool requires /bin/sh")
	}
}

// runTool executes a single named tool with the given params and returns its output.
// Fails the test if the tool returns an error.
func runTool(t *testing.T, reg *tool.Registry, name string, params map[string]any) string {
	t.Helper()
	return runToolContext(context.Background(), t, reg, name, params)
}

func withPathWorkspace(ctx context.Context, params map[string]any) context.Context {
	p, _ := params["path"].(string)
	if p == "" || !filepath.IsAbs(p) {
		return ctx
	}
	return tool.WithWorkspace(ctx, filepath.Dir(p))
}

func runToolContext(
	ctx context.Context,
	t *testing.T,
	reg *tool.Registry,
	name string,
	params map[string]any,
) string {
	t.Helper()
	ctx = withPathWorkspace(ctx, params)
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	res := reg.Execute(ctx, fmt.Sprintf("call-%s", name), name, raw)
	if res.IsError {
		t.Fatalf("tool %q returned error: %s", name, res.Output)
	}
	return res.Output
}

// runToolExpectError executes a tool and asserts it returns an error.
func runToolExpectError(t *testing.T, reg *tool.Registry, name string, params map[string]any) string {
	t.Helper()
	raw, _ := json.Marshal(params)
	res := reg.Execute(withPathWorkspace(context.Background(), params), "call-err", name, raw)
	if !res.IsError {
		t.Fatalf("tool %q: expected error, got: %q", name, res.Output)
	}
	return res.Output
}

// ── tests ─────────────────────────────────────────────────────────────────────

// TestTools_FullFileWorkflow simulates the complete agent file-operation cycle:
//  1. read a pre-existing seed file
//  2. write (create) a new file with structured content
//  3. edit — append a new section to the file
//  4. edit — remove (blank out) a line from the file
//  5. delete — remove the file from disk
func TestTools_FullFileWorkflow(t *testing.T) {
	reg := toolsRegistry()
	dir := t.TempDir()

	// ── Step 0: seed file ─────────────────────────────────────────────────────
	// Pre-create a file that the agent will "discover" in the directory.
	seedPath := filepath.Join(dir, "README.md")
	seedContent := "# Project\n\nThis is the project root.\n"
	if err := os.WriteFile(seedPath, []byte(seedContent), 0o644); err != nil {
		t.Fatalf("write seed: %v", err)
	}

	// ── Step 1: read the seed file ────────────────────────────────────────────
	t.Log("Step 1: read existing file")
	out := runTool(t, reg, "read", map[string]any{"path": seedPath})

	if !strings.Contains(out, "# Project") {
		t.Errorf("read: expected seed content, got:\n%s", out)
	}
	if !strings.Contains(out, "1|") {
		t.Errorf("read: output should contain line numbers, got:\n%s", out)
	}
	t.Logf("read output:\n%s", out)

	// ── Step 2: write (create) a new file ────────────────────────────────────
	t.Log("Step 2: create new file with content")
	targetPath := filepath.Join(dir, "notes.md")
	initialContent := "# Notes\n\n## TODO\n\n- task one\n- task two\n\n## END\n"

	out = runTool(t, reg, "write", map[string]any{
		"path":    targetPath,
		"content": initialContent,
	})

	if !strings.Contains(out, targetPath) {
		t.Errorf("write: output should confirm path, got: %q", out)
	}

	got, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("verify write: %v", err)
	}
	if string(got) != initialContent {
		t.Errorf("write: file content mismatch\nwant: %q\ngot:  %q", initialContent, string(got))
	}
	t.Logf("created %s (%d bytes)", targetPath, len(got))

	// ── Step 3: edit — append a new section ──────────────────────────────────
	t.Log("Step 3: append new section via edit")
	out = runTool(t, reg, "edit", map[string]any{
		"path":       targetPath,
		"old_string": "## END\n",
		"new_string": "## END\n\n## Done\n\n- task three (added by agent)\n",
	})

	if !strings.Contains(out, "+ ## Done") {
		t.Errorf("edit (append): diff should show added section, got:\n%s", out)
	}

	got, _ = os.ReadFile(targetPath)
	if !strings.Contains(string(got), "task three") {
		t.Errorf("edit (append): 'task three' not found in file:\n%s", string(got))
	}
	t.Logf("after append:\n%s", string(got))

	// ── Step 4: edit — remove a line from the file ───────────────────────────
	t.Log("Step 4: remove a line via edit")
	out = runTool(t, reg, "edit", map[string]any{
		"path":       targetPath,
		"old_string": "- task two\n",
		"new_string": "",
	})

	if !strings.Contains(out, "- - task two") {
		t.Errorf("edit (remove): diff should show removed line, got:\n%s", out)
	}

	got, _ = os.ReadFile(targetPath)
	if strings.Contains(string(got), "task two") {
		t.Errorf("edit (remove): 'task two' should be gone, file:\n%s", string(got))
	}
	if !strings.Contains(string(got), "task one") {
		t.Errorf("edit (remove): 'task one' should still be present, file:\n%s", string(got))
	}
	t.Logf("after removal:\n%s", string(got))

	// ── Step 5: delete the file ───────────────────────────────────────────────
	t.Log("Step 5: delete file")
	out = runTool(t, reg, "delete", map[string]any{"path": targetPath})

	if !strings.Contains(out, "Deleted") {
		t.Errorf("delete: output should confirm deletion, got: %q", out)
	}
	if _, err := os.Stat(targetPath); !os.IsNotExist(err) {
		t.Errorf("delete: file %s should no longer exist", targetPath)
	}
	t.Logf("deleted: %s", out)

	// The seed file should be untouched.
	if _, err := os.Stat(seedPath); err != nil {
		t.Errorf("seed file should still exist: %v", err)
	}
}

// TestTools_ReadLineRange verifies the agent can read only the lines it needs.
func TestTools_ReadLineRange(t *testing.T) {
	reg := toolsRegistry()
	dir := t.TempDir()

	path := filepath.Join(dir, "large.txt")
	lines := make([]string, 20)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %02d content", i+1)
	}
	os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644) //nolint:errcheck

	out := runTool(t, reg, "read", map[string]any{
		"path":       path,
		"start_line": 5,
		"end_line":   8,
	})

	for _, want := range []string{"5|line 05", "6|line 06", "7|line 07", "8|line 08"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "4|") || strings.Contains(out, "9|") {
		t.Errorf("lines outside range 5-8 leaked into output:\n%s", out)
	}
}

// TestTools_WriteCreatesDirectories verifies that write creates missing parents.
func TestTools_WriteCreatesDirectories(t *testing.T) {
	reg := toolsRegistry()
	dir := t.TempDir()
	deep := filepath.Join(dir, "a", "b", "c", "file.txt")

	runTool(t, reg, "write", map[string]any{"path": deep, "content": "hello"})

	got, err := os.ReadFile(deep)
	if err != nil {
		t.Fatalf("file should exist: %v", err)
	}
	if string(got) != "hello" {
		t.Errorf("content: want 'hello', got %q", string(got))
	}
}

// TestTools_EditAmbiguousString verifies that edit refuses ambiguous replacements.
func TestTools_EditAmbiguousString(t *testing.T) {
	reg := toolsRegistry()
	dir := t.TempDir()
	path := filepath.Join(dir, "dup.txt")
	os.WriteFile(path, []byte("foo\nfoo\nfoo\n"), 0o644) //nolint:errcheck

	out := runToolExpectError(t, reg, "edit", map[string]any{
		"path":       path,
		"old_string": "foo",
		"new_string": "bar",
	})

	if !strings.Contains(out, "3 times") {
		t.Errorf("error should mention occurrence count, got: %q", out)
	}

	// File must not be modified.
	got, _ := os.ReadFile(path)
	if strings.Contains(string(got), "bar") {
		t.Error("file should not be modified on ambiguous edit")
	}
}

// TestTools_DeleteNonExistentFile verifies graceful error handling.
func TestTools_DeleteNonExistentFile(t *testing.T) {
	reg := toolsRegistry()
	out := runToolExpectError(t, reg, "delete", map[string]any{
		"path": "/nonexistent/path/ghost.txt",
	})
	if out == "" {
		t.Error("expected non-empty error message")
	}
}

// TestTools_AllToolsInRegistry verifies all static built-in tools are discoverable and
// have valid schemas — the same check the LLM sees before deciding which to call.
func TestTools_AllToolsInRegistry(t *testing.T) {
	reg := toolsRegistry()
	defs := reg.Definitions()

	byName := make(map[string]bool)
	for _, d := range defs {
		byName[d.Name] = true
		if d.Description == "" {
			t.Errorf("%s: description must not be empty", d.Name)
		}
		var schema map[string]any
		if err := json.Unmarshal(d.Parameters, &schema); err != nil {
			t.Errorf("%s: invalid JSON schema: %v", d.Name, err)
		}
		if schema["type"] != "object" {
			t.Errorf("%s: schema root type must be 'object'", d.Name)
		}
	}

	for _, want := range []string{
		"read", "write", "edit", "delete", "glob", "grep", "list", "bash",
		"todo_read", "todo_write", "patch", "webfetch", "websearch",
	} {
		if !byName[want] {
			t.Errorf("tool %q not found in registry", want)
		}
	}
}

// TestTools_ListShallowListsDirectory verifies that list can return immediate contents.
func TestTools_ListShallowListsDirectory(t *testing.T) {
	reg := toolsRegistry()
	dir := t.TempDir()

	os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main"), 0o644) //nolint:errcheck
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module test"), 0o644)   //nolint:errcheck
	os.MkdirAll(filepath.Join(dir, "internal"), 0o755)                         //nolint:errcheck
	os.WriteFile(filepath.Join(dir, ".hidden"), []byte("x"), 0o644)            //nolint:errcheck

	out := runTool(t, reg, "list", map[string]any{"path": dir, "recursive": false})

	if !strings.Contains(out, "main.go") {
		t.Errorf("ls: expected main.go in output:\n%s", out)
	}
	if !strings.Contains(out, "go.mod") {
		t.Errorf("ls: expected go.mod in output:\n%s", out)
	}
	if !strings.Contains(out, "internal/") {
		t.Errorf("ls: expected internal/ dir in output:\n%s", out)
	}
	if strings.Contains(out, ".hidden") {
		t.Errorf("ls: hidden files should be skipped:\n%s", out)
	}

	// Directories must appear before files.
	dirIdx := strings.Index(out, "internal/")
	fileIdx := strings.Index(out, "main.go")
	if dirIdx > fileIdx {
		t.Errorf("ls: directories should appear before files:\n%s", out)
	}
}

// TestTools_DiscoveryWorkflow simulates the typical agent pattern:
// list → read → write, mirroring how an agent explores a project.
func TestTools_DiscoveryWorkflow(t *testing.T) {
	reg := toolsRegistry()
	dir := t.TempDir()

	// Seed project structure.
	os.MkdirAll(filepath.Join(dir, "src"), 0o755)                                                         //nolint:errcheck
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("# My Project\n\nA simple project.\n"), 0o644)   //nolint:errcheck
	os.WriteFile(filepath.Join(dir, "src", "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644) //nolint:errcheck

	// Step 1: list — agent discovers the project layout.
	t.Log("Step 1: discover project structure via list")
	listing := runTool(t, reg, "list", map[string]any{"path": dir, "recursive": false})
	if !strings.Contains(listing, "README.md") {
		t.Fatalf("ls: README.md not found:\n%s", listing)
	}
	if !strings.Contains(listing, "src/") {
		t.Fatalf("ls: src/ dir not found:\n%s", listing)
	}
	t.Logf("ls output:\n%s", listing)

	// Step 2: read — agent reads the README.
	t.Log("Step 2: read README.md")
	readOut := runTool(t, reg, "read", map[string]any{
		"path": filepath.Join(dir, "README.md"),
	})
	if !strings.Contains(readOut, "My Project") {
		t.Fatalf("read: README content missing:\n%s", readOut)
	}
	t.Logf("read output:\n%s", readOut)

	// Step 3: write — agent creates a new file in the project.
	t.Log("Step 3: create new file based on discovered context")
	newFile := filepath.Join(dir, "CONTRIBUTING.md")
	runTool(t, reg, "write", map[string]any{
		"path":    newFile,
		"content": "# Contributing\n\nSee README for project info.\n",
	})

	got, err := os.ReadFile(newFile)
	if err != nil {
		t.Fatalf("new file should exist: %v", err)
	}
	if !strings.Contains(string(got), "Contributing") {
		t.Errorf("new file content wrong: %q", string(got))
	}

	// Step 4: list again — agent verifies the new file appeared.
	t.Log("Step 4: verify new file appears in list")
	listing2 := runTool(t, reg, "list", map[string]any{"path": dir, "recursive": false})
	if !strings.Contains(listing2, "CONTRIBUTING.md") {
		t.Errorf("ls: CONTRIBUTING.md not found after write:\n%s", listing2)
	}
	t.Logf("ls after write:\n%s", listing2)
}

// ── Stage 7: Search tools ─────────────────────────────────────────────────────

// seedSearchProject creates a multi-package Go project tree used by all search tests.
//
//	project/
//	  main.go           — contains TODO and package main
//	  go.mod
//	  internal/
//	    config/
//	      config.go     — contains TODO
//	    handler/
//	      handler.go
//	      handler_test.go
//	  vendor/
//	    lib.go
//	  README.md
func seedSearchProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	files := map[string]string{
		"main.go":                          "package main\n\n// TODO: add flags\nfunc main() {}\n",
		"go.mod":                           "module example.com/project\n\ngo 1.21\n",
		"internal/config/config.go":        "package config\n\n// TODO: validate fields\ntype Config struct {\n\tDebug bool\n}\n",
		"internal/handler/handler.go":      "package handler\n\nimport \"fmt\"\n\nfunc Handle() {\n\tfmt.Println(\"handled\")\n}\n",
		"internal/handler/handler_test.go": "package handler_test\n\nimport \"testing\"\n\nfunc TestHandle(t *testing.T) {}\n",
		"vendor/lib.go":                    "package lib\n",
		"README.md":                        "# Example Project\n\nSee TODO comments in code.\n",
	}

	for rel, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	return dir
}

// TestTools_GlobFindGoFiles verifies glob finds all .go files recursively.
func TestTools_GlobFindGoFiles(t *testing.T) {
	reg := toolsRegistry()
	dir := seedSearchProject(t)

	out := runTool(t, reg, "glob", map[string]any{
		"pattern":  "**/*.go",
		"base_dir": dir,
	})

	for _, want := range []string{"main.go", "config.go", "handler.go", "handler_test.go", "lib.go"} {
		if !strings.Contains(out, want) {
			t.Errorf("glob **/*.go: expected %q in output:\n%s", want, out)
		}
	}
	if strings.Contains(out, "README.md") {
		t.Errorf("glob **/*.go: README.md should not match:\n%s", out)
	}
	t.Logf("glob output:\n%s", out)
}

// TestTools_GlobSpecificDir verifies glob respects a path prefix in the pattern.
func TestTools_GlobSpecificDir(t *testing.T) {
	reg := toolsRegistry()
	dir := seedSearchProject(t)

	out := runTool(t, reg, "glob", map[string]any{
		"pattern":  "internal/**/*.go",
		"base_dir": dir,
	})

	if !strings.Contains(out, "config.go") {
		t.Errorf("expected config.go:\n%s", out)
	}
	if !strings.Contains(out, "handler.go") {
		t.Errorf("expected handler.go:\n%s", out)
	}
	// vendor should not match internal/**.
	if strings.Contains(out, "vendor") {
		t.Errorf("vendor must not match internal/**:\n%s", out)
	}
}

// TestTools_GlobNoMatch verifies glob returns a clear message when nothing matches.
func TestTools_GlobNoMatch(t *testing.T) {
	reg := toolsRegistry()
	dir := seedSearchProject(t)

	out := runTool(t, reg, "glob", map[string]any{
		"pattern":  "**/*.ts",
		"base_dir": dir,
	})

	if !strings.Contains(out, "No files matched") {
		t.Errorf("expected 'No files matched', got:\n%s", out)
	}
}

// TestTools_GrepFindTODOs verifies grep finds TODO comments in Go files.
func TestTools_GrepFindTODOs(t *testing.T) {
	reg := toolsRegistry()
	dir := seedSearchProject(t)

	out := runTool(t, reg, "grep", map[string]any{
		"pattern": "TODO",
		"path":    dir,
		"include": "*.go",
	})

	if !strings.Contains(out, "TODO") {
		t.Errorf("expected TODO matches:\n%s", out)
	}
	// Both main.go and config.go have TODOs.
	if !strings.Contains(out, "main.go") {
		t.Errorf("expected match in main.go:\n%s", out)
	}
	if !strings.Contains(out, "config.go") {
		t.Errorf("expected match in config.go:\n%s", out)
	}
	// handler.go has no TODO.
	if strings.Contains(out, "handler.go:") && !strings.Contains(out, "TODO") {
		t.Errorf("unexpected handler.go match without TODO:\n%s", out)
	}
	t.Logf("grep TODO output:\n%s", out)
}

// TestTools_GrepCaseInsensitive verifies case-insensitive mode.
func TestTools_GrepCaseInsensitive(t *testing.T) {
	reg := toolsRegistry()
	dir := seedSearchProject(t)

	out := runTool(t, reg, "grep", map[string]any{
		"pattern":          "todo",
		"path":             dir,
		"case_insensitive": true,
	})

	if !strings.Contains(out, "TODO") {
		t.Errorf("case-insensitive grep for 'todo' should match TODO:\n%s", out)
	}
}

// TestTools_GrepExcludeTests verifies that test files can be excluded.
func TestTools_GrepExcludeTests(t *testing.T) {
	reg := toolsRegistry()
	dir := seedSearchProject(t)

	out := runTool(t, reg, "grep", map[string]any{
		"pattern": "func ",
		"path":    dir,
		"include": "*.go",
		"exclude": "*_test.go",
	})

	if strings.Contains(out, "handler_test.go") {
		t.Errorf("handler_test.go should be excluded:\n%s", out)
	}
	if !strings.Contains(out, "func ") {
		t.Errorf("expected func matches in non-test files:\n%s", out)
	}
}

// TestTools_GrepNoMatch verifies grep returns a clear message when nothing matches.
func TestTools_GrepNoMatch(t *testing.T) {
	reg := toolsRegistry()
	dir := seedSearchProject(t)

	out := runTool(t, reg, "grep", map[string]any{
		"pattern": "XYZNONEXISTENT999",
		"path":    dir,
	})

	if !strings.Contains(out, "No matches") {
		t.Errorf("expected 'No matches', got:\n%s", out)
	}
}

// TestTools_ListRecursive verifies list shows the full tree.
func TestTools_ListRecursive(t *testing.T) {
	reg := toolsRegistry()
	dir := seedSearchProject(t)

	out := runTool(t, reg, "list", map[string]any{"path": dir})

	for _, want := range []string{"main.go", "internal", "config", "handler", "README.md"} {
		if !strings.Contains(out, want) {
			t.Errorf("list: expected %q in recursive output:\n%s", want, out)
		}
	}
	// Tree connectors must be present.
	if !strings.Contains(out, "├──") && !strings.Contains(out, "└──") {
		t.Errorf("list: expected tree connectors:\n%s", out)
	}
	t.Logf("list output:\n%s", out)
}

// TestTools_ListNonRecursive verifies list with recursive=false only shows top level.
func TestTools_ListNonRecursive(t *testing.T) {
	reg := toolsRegistry()
	dir := seedSearchProject(t)

	out := runTool(t, reg, "list", map[string]any{
		"path":      dir,
		"recursive": false,
	})

	// Top-level items should appear.
	if !strings.Contains(out, "main.go") {
		t.Errorf("list non-recursive: expected main.go:\n%s", out)
	}
	// Nested items must not appear.
	if strings.Contains(out, "config.go") {
		t.Errorf("list non-recursive: config.go must not appear:\n%s", out)
	}
}

// TestTools_ListMaxDepth verifies depth limiting works.
func TestTools_ListMaxDepth(t *testing.T) {
	reg := toolsRegistry()
	dir := seedSearchProject(t)

	// max_depth=1: see internal/ dir and its immediate children, not grandchildren.
	out := runTool(t, reg, "list", map[string]any{
		"path":      dir,
		"max_depth": 1,
	})

	if !strings.Contains(out, "internal") {
		t.Errorf("list max_depth=1: expected internal/:\n%s", out)
	}
	// config.go is at depth 2 — should NOT appear at max_depth=1.
	if strings.Contains(out, "config.go") {
		t.Errorf("list max_depth=1: config.go should not appear:\n%s", out)
	}
}

// TestTools_SearchWorkflow simulates the agent's codebase navigation workflow:
//  1. list  — understand project structure
//  2. glob  — find all Go files
//  3. grep  — find files containing TODO
//  4. read  — read one of the matched files
//
// Scenario: "find all Go files with TODO" — exercises the search-tool chain
// end-to-end against a small synthetic project.
func TestTools_SearchWorkflow(t *testing.T) {
	reg := toolsRegistry()
	dir := seedSearchProject(t)

	// Step 1: list — agent explores the project tree.
	t.Log("Step 1: list project structure")
	listing := runTool(t, reg, "list", map[string]any{"path": dir})
	if !strings.Contains(listing, "internal") {
		t.Fatalf("list: internal/ not found:\n%s", listing)
	}
	t.Logf("list:\n%s", listing)

	// Step 2: glob — collect all .go files.
	t.Log("Step 2: glob all Go files")
	globOut := runTool(t, reg, "glob", map[string]any{
		"pattern":  "**/*.go",
		"base_dir": dir,
	})
	if !strings.Contains(globOut, "main.go") {
		t.Fatalf("glob: main.go not found:\n%s", globOut)
	}
	t.Logf("glob:\n%s", globOut)

	// Step 3: grep — find TODO comments in .go files.
	t.Log("Step 3: grep TODO in Go files")
	grepOut := runTool(t, reg, "grep", map[string]any{
		"pattern": "TODO",
		"path":    dir,
		"include": "*.go",
	})
	if !strings.Contains(grepOut, "TODO") {
		t.Fatalf("grep: no TODO found:\n%s", grepOut)
	}
	t.Logf("grep:\n%s", grepOut)

	// Step 4: read — read main.go to see the TODO in context.
	t.Log("Step 4: read main.go")
	mainPath := filepath.Join(dir, "main.go")
	readOut := runTool(t, reg, "read", map[string]any{"path": mainPath})
	if !strings.Contains(readOut, "TODO") {
		t.Fatalf("read: TODO not in main.go content:\n%s", readOut)
	}
	t.Logf("read:\n%s", readOut)
}

// TestTools_SystemPromptContainsCWDAndTools verifies that the agent system prompt
// includes the working directory and all registered tool names.
func TestTools_SystemPromptContainsCWDAndTools(t *testing.T) {
	reg := toolsRegistry()
	prompt := agent.BuildSystemPrompt(reg, "/tmp/integration-ws")

	if !strings.Contains(prompt, "Ulmi") {
		t.Error("system prompt should identify the agent as Ulmi")
	}
	if !strings.Contains(prompt, "Working directory: /tmp/integration-ws") {
		t.Error("system prompt should include the pinned working directory")
	}

	for _, toolName := range []string{"read", "write", "edit", "delete", "glob", "grep", "list", "bash"} {
		if !strings.Contains(prompt, toolName) {
			t.Errorf("system prompt missing tool %q", toolName)
		}
	}

	t.Logf("system prompt:\n%s", prompt)
}

// ── Stage 8: bash + permission ────────────────────────────────────────────────

// TestTools_BashSuccess verifies that bash executes a command and returns output.
func TestTools_BashSuccess(t *testing.T) {
	requireUnixShell(t)
	reg := toolsRegistry()
	out := runTool(t, reg, "bash", map[string]any{"command": "echo hello_e2e"})
	if !strings.Contains(out, "hello_e2e") {
		t.Errorf("expected 'hello_e2e' in output, got: %q", out)
	}
	t.Logf("bash echo output: %q", out)
}

// TestTools_BashWorkingDir verifies that working_dir is respected.
func TestTools_BashWorkingDir(t *testing.T) {
	requireUnixShell(t)
	reg := toolsRegistry()
	dir := t.TempDir()
	out := runTool(t, reg, "bash", map[string]any{
		"command":     "pwd",
		"working_dir": dir,
	})
	// On macOS, TempDir may be under /private/var/... (symlink of /var/...).
	if !strings.Contains(out, filepath.Base(dir)) {
		t.Errorf("expected %q to appear in pwd output, got: %q", dir, out)
	}
	t.Logf("bash pwd output: %q", out)
}

// TestTools_BashNonZeroExit verifies that non-zero exit codes appear in output
// (not as a tool error), so the model can reason about them.
func TestTools_BashNonZeroExit(t *testing.T) {
	requireUnixShell(t)
	reg := toolsRegistry()
	raw, _ := json.Marshal(map[string]any{"command": "exit 1"})
	res := reg.Execute(context.Background(), "call-bash-exit", "bash", raw)

	// Non-zero exit should NOT be an error result; output contains exit info.
	if res.IsError {
		t.Errorf("non-zero exit should not be IsError; got output: %q", res.Output)
	}
	if !strings.Contains(res.Output, "exit") {
		t.Errorf("expected exit info in output, got: %q", res.Output)
	}
	t.Logf("bash exit 1 output: %q", res.Output)
}

// TestTools_BashTimeout verifies that a timed-out command returns an error result.
func TestTools_BashTimeout(t *testing.T) {
	requireUnixShell(t)
	reg := toolsRegistry()
	raw, _ := json.Marshal(map[string]any{
		"command": "sleep 10",
		"timeout": 1,
	})
	res := reg.Execute(context.Background(), "call-bash-timeout", "bash", raw)
	if !res.IsError {
		t.Errorf("timeout should produce IsError=true; output: %q", res.Output)
	}
	if !strings.Contains(res.Output, "timed out") {
		t.Errorf("expected 'timed out' in error output, got: %q", res.Output)
	}
	t.Logf("bash timeout output: %q", res.Output)
}

// TestTools_BashCreatesFile verifies a full bash → file-system interaction.
func TestTools_BashCreatesFile(t *testing.T) {
	requireUnixShell(t)
	reg := toolsRegistry()
	dir := t.TempDir()
	targetFile := filepath.Join(dir, "created_by_bash.txt")

	// bash creates a file.
	runTool(t, reg, "bash", map[string]any{
		"command":     fmt.Sprintf("echo 'bash was here' > %s", targetFile),
		"working_dir": dir,
	})

	// read confirms its existence.
	out := runTool(t, reg, "read", map[string]any{"path": targetFile})
	if !strings.Contains(out, "bash was here") {
		t.Errorf("expected 'bash was here' from bash-created file; got: %q", out)
	}
	t.Logf("read output after bash write: %q", out)
}

// ── Permission system ─────────────────────────────────────────────────────────

// TestPermission_AllowByDefault verifies read-only tools default to Allow.
func TestPermission_AllowByDefault(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{}, nil)
	for _, toolName := range []string{"read", "glob", "grep", "list"} {
		lvl := eval.Evaluate(toolName, "/some/path")
		if lvl != permission.Allow {
			t.Errorf("%s default: want Allow, got %v", toolName, lvl)
		}
	}
}

func TestPermission_MutatingToolsDefaultToAsk(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{}, nil)
	for _, toolName := range []string{"write", "edit", "delete", "patch"} {
		lvl := eval.Evaluate(toolName, "/some/path")
		if lvl != permission.Ask {
			t.Errorf("%s default: want Ask, got %v", toolName, lvl)
		}
	}
}

// TestPermission_BashDefaultsToAsk verifies bash requires confirmation by default.
func TestPermission_BashDefaultsToAsk(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{}, nil)
	lvl := eval.Evaluate("bash", "echo hi")
	if lvl != permission.Ask {
		t.Errorf("bash default: want Ask, got %v", lvl)
	}
}

// TestPermission_GlobalAllowBash verifies that global bash:allow works.
func TestPermission_GlobalAllowBash(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{Bash: "allow"}, nil)
	if lvl := eval.Evaluate("bash", "ls"); lvl != permission.Allow {
		t.Errorf("global bash allow: want Allow, got %v", lvl)
	}
}

// TestPermission_GlobalDenyBash verifies that global bash:deny works.
func TestPermission_GlobalDenyBash(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{Bash: "deny"}, nil)
	if lvl := eval.Evaluate("bash", "ls"); lvl != permission.Deny {
		t.Errorf("global bash deny: want Deny, got %v", lvl)
	}
}

// TestPermission_RulesDenyDangerousCommand verifies that a specific pattern rule
// blocks dangerous commands even when global level is "allow".
func TestPermission_RulesDenyDangerousCommand(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{
		Bash: "allow",
		Rules: []config.PermissionRule{
			{Pattern: "rm -rf", Bash: "deny"},
		},
	}, nil)

	// Dangerous command → denied by rule.
	if lvl := eval.Evaluate("bash", "rm -rf /important"); lvl != permission.Deny {
		t.Errorf("rm -rf rule: want Deny, got %v", lvl)
	}
	// Safe command → global allow.
	if lvl := eval.Evaluate("bash", "echo hello"); lvl != permission.Allow {
		t.Errorf("safe command: want Allow, got %v", lvl)
	}
}

// TestPermission_PriorityChain verifies all four levels of the priority chain.
func TestPermission_PriorityChain(t *testing.T) {
	// Rule: sudo → deny
	// Agent: write → deny
	// Global: bash → allow
	// Default: read → allow (unchanged)
	eval := permission.New(config.PermissionsConfig{
		Bash: "allow",
		Rules: []config.PermissionRule{
			{Pattern: "sudo", Bash: "deny"},
		},
	}, map[string]string{"write": "deny"})

	// 1. Rule wins over global allow.
	if lvl := eval.Evaluate("bash", "sudo rm something"); lvl != permission.Deny {
		t.Errorf("rule > global: want Deny for sudo, got %v", lvl)
	}
	// 2. Global allow for non-sudo bash.
	if lvl := eval.Evaluate("bash", "ls -la"); lvl != permission.Allow {
		t.Errorf("global bash allow: want Allow, got %v", lvl)
	}
	// 3. Agent tool deny for write.
	if lvl := eval.Evaluate("write", "/tmp/file"); lvl != permission.Deny {
		t.Errorf("agent tools: want Deny for write, got %v", lvl)
	}
	// 4. Default allow for read.
	if lvl := eval.Evaluate("read", "/tmp/file"); lvl != permission.Allow {
		t.Errorf("default: want Allow for read, got %v", lvl)
	}
}

// TestPermission_RegistryCheckerAllowed verifies that an "allow" permission checker
// lets the tool execute normally.
func TestPermission_RegistryCheckerAllowed(t *testing.T) {
	requireUnixShell(t)
	reg := toolsRegistry()
	// Set checker that allows everything.
	reg.SetPermissionChecker(func(_ context.Context, _ string, _ json.RawMessage) bool { return true })

	out := runTool(t, reg, "bash", map[string]any{"command": "echo allowed"})
	if !strings.Contains(out, "allowed") {
		t.Errorf("expected 'allowed' in output, got: %q", out)
	}
}

// TestPermission_RegistryCheckerDenied verifies that a "deny" permission checker
// blocks tool execution and returns an error result.
func TestPermission_RegistryCheckerDenied(t *testing.T) {
	reg := toolsRegistry()
	// Set checker that denies everything.
	reg.SetPermissionChecker(func(_ context.Context, _ string, _ json.RawMessage) bool { return false })

	raw, _ := json.Marshal(map[string]any{"command": "echo should_not_run"})
	res := reg.Execute(context.Background(), "call-denied", "bash", raw)

	if !res.IsError {
		t.Errorf("denied tool should be IsError=true; output: %q", res.Output)
	}
	if !strings.Contains(res.Output, "permission denied") {
		t.Errorf("expected 'permission denied' in output, got: %q", res.Output)
	}
	t.Logf("denied output: %q", res.Output)
}

// TestPermission_NonInteractiveDenyAsk verifies that "ask"-level permissions are
// auto-denied in non-interactive mode (via the registry checker).
func TestPermission_NonInteractiveDenyAsk(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{}, nil) // bash → Ask by default

	reg := toolsRegistry()
	// Non-interactive checker: allow only if level is Allow (ask → deny).
	reg.SetPermissionChecker(func(_ context.Context, toolName string, params json.RawMessage) bool {
		var p map[string]json.RawMessage
		json.Unmarshal(params, &p) //nolint:errcheck
		subject := ""
		key := "path"
		if toolName == "bash" {
			key = "command"
		}
		if raw, ok := p[key]; ok {
			json.Unmarshal(raw, &subject) //nolint:errcheck
		}
		return eval.Evaluate(toolName, subject) == permission.Allow
	})

	// bash is "ask" by default → auto-denied in non-interactive mode.
	raw, _ := json.Marshal(map[string]any{"command": "echo hi"})
	res := reg.Execute(context.Background(), "call-ask-auto-deny", "bash", raw)
	if !res.IsError {
		t.Errorf("ask-level bash should be auto-denied; output: %q", res.Output)
	}

	// read is "allow" by default → passes through.
	dir := t.TempDir()
	seedFile := filepath.Join(dir, "seed.txt")
	os.WriteFile(seedFile, []byte("content"), 0o644) //nolint:errcheck
	readOut := runTool(t, reg, "read", map[string]any{"path": seedFile})
	if !strings.Contains(readOut, "content") {
		t.Errorf("read should succeed; got: %q", readOut)
	}
}

// TestPermission_AllowedCommandExecutes verifies the full flow:
// allowed bash command → executes → result returned.
func TestPermission_AllowedCommandExecutes(t *testing.T) {
	requireUnixShell(t)
	reg := toolsRegistry()
	eval := permission.New(config.PermissionsConfig{Bash: "allow"}, nil)

	reg.SetPermissionChecker(func(_ context.Context, toolName string, params json.RawMessage) bool {
		var p map[string]json.RawMessage
		json.Unmarshal(params, &p) //nolint:errcheck
		subject := ""
		key := "path"
		if toolName == "bash" {
			key = "command"
		}
		if raw, ok := p[key]; ok {
			json.Unmarshal(raw, &subject) //nolint:errcheck
		}
		lvl := eval.Evaluate(toolName, subject)
		return lvl == permission.Allow
	})

	out := runTool(t, reg, "bash", map[string]any{"command": "echo explicitly_allowed"})
	if !strings.Contains(out, "explicitly_allowed") {
		t.Errorf("expected 'explicitly_allowed', got: %q", out)
	}
}

// ── Stage 9: Agent Engine integration tests ───────────────────────────────────

// TestPlanAgent_CannotModifyFiles verifies that the plan agent's tool registry
// does not expose any file-modification or shell-execution tools.
func TestPlanAgent_CannotModifyFiles(t *testing.T) {
	all := toolsRegistry()

	planDef, ok := agent.Lookup("plan")
	if !ok {
		t.Fatal("plan agent not found in built-in registry")
	}

	planTools := agent.BuildTools(planDef, all)

	// Plan agent MUST NOT have write/edit/delete/bash.
	forbidden := []string{"write", "edit", "delete", "bash"}
	for _, name := range forbidden {
		if _, found := planTools.Get(name); found {
			t.Errorf("plan agent tool registry contains forbidden tool %q", name)
		}
	}

	// Plan agent MUST have all read-only exploration tools.
	required := []string{"read", "glob", "grep", "list", "webfetch", "websearch"}
	for _, name := range required {
		if _, found := planTools.Get(name); !found {
			t.Errorf("plan agent tool registry is missing required tool %q", name)
		}
	}

	// Attempting to execute a write via the plan registry must return an error result.
	dir := t.TempDir()
	targetFile := filepath.Join(dir, "should_not_be_created.txt")
	raw, _ := json.Marshal(map[string]any{
		"path":    targetFile,
		"content": "plan agent should not write this",
	})
	res := planTools.Execute(context.Background(), "call-write", "write", raw)
	if !res.IsError {
		t.Errorf("write via plan agent registry should produce an error result, got output: %q", res.Output)
	}
	if !strings.Contains(res.Output, "not found") {
		t.Errorf("expected 'not found' in error output, got: %q", res.Output)
	}

	// Confirm the file was not created.
	if _, err := os.Stat(targetFile); err == nil {
		t.Error("write succeeded even though plan agent should not have the write tool")
	}
	t.Logf("plan agent correctly denied write: %q", res.Output)
}

// TestPlanAgent_CanReadFiles verifies that the plan agent can still read files.
func TestPlanAgent_CanReadFiles(t *testing.T) {
	all := toolsRegistry()
	planDef, ok := agent.Lookup("plan")
	if !ok {
		t.Fatal("plan agent not found")
	}
	planTools := agent.BuildTools(planDef, all)

	dir := t.TempDir()
	seedFile := filepath.Join(dir, "readme.txt")
	if err := os.WriteFile(seedFile, []byte("hello from plan agent test"), 0o644); err != nil {
		t.Fatalf("write seed file: %v", err)
	}

	out := runTool(t, planTools, "read", map[string]any{"path": seedFile})
	if !strings.Contains(out, "hello from plan agent test") {
		t.Errorf("plan agent read failed; got: %q", out)
	}
}

// TestBuildAgent_HasAllTools verifies the build agent is granted all tools.
func TestBuildAgent_HasAllTools(t *testing.T) {
	all := toolsRegistry()
	buildDef, ok := agent.Lookup("build")
	if !ok {
		t.Fatal("build agent not found")
	}

	buildTools := agent.BuildTools(buildDef, all)

	// Build agent receives the same registry reference (no copy).
	if buildTools != all {
		t.Error("BuildTools for build agent should return the original full registry")
	}

	required := []string{
		"read", "write", "edit", "delete", "glob", "grep", "list", "bash",
		"todo_read", "todo_write", "patch", "webfetch", "websearch",
	}
	for _, name := range required {
		if _, found := buildTools.Get(name); !found {
			t.Errorf("build agent tool registry is missing required tool %q", name)
		}
	}
}

// TestPlanAgent_SystemPromptMentionsPlanMode verifies the plan prompt is distinct.
func TestPlanAgent_SystemPromptMentionsPlanMode(t *testing.T) {
	all := toolsRegistry()
	planDef, ok := agent.Lookup("plan")
	if !ok {
		t.Fatal("plan agent not found")
	}
	planTools := agent.BuildTools(planDef, all)
	prompt := agent.BuildSystemPromptForAgent(planDef, planTools, "/tmp/integration-ws")

	keywords := []string{"plan", "read-only", "Working directory:"}
	for _, kw := range keywords {
		if !strings.Contains(prompt, kw) {
			t.Errorf("plan system prompt missing %q\n---\n%s", kw, prompt)
		}
	}

	// Plan prompt must NOT instruct the model to modify files.
	if strings.Contains(prompt, "create, and modif") {
		t.Error("plan system prompt should not mention creating or modifying files")
	}
}
