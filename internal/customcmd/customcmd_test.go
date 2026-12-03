package customcmd_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/customcmd"
)

const testCommand = `---
description: "Run tests and fix failures"
agent: build
model: ollama/qwen3
allowed-tools: [bash, read, edit]
argument-hint: "[package]"
---
Run go test {{args}} ./... and fix any failures.

Git status:
!` + "`echo staged`" + `
`

func TestParseBytes_Full(t *testing.T) {
	t.Parallel()
	cmd, err := customcmd.ParseBytes([]byte(testCommand), "test.md")
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}

	if cmd.Name != "test" {
		t.Errorf("name = %q, want test", cmd.Name)
	}
	if cmd.Description != "Run tests and fix failures" {
		t.Errorf("description = %q", cmd.Description)
	}
	if cmd.Agent != "build" {
		t.Errorf("agent = %q", cmd.Agent)
	}
	if cmd.Model != "ollama/qwen3" {
		t.Errorf("model = %q", cmd.Model)
	}
	if len(cmd.AllowedTools) != 3 {
		t.Errorf("allowed-tools = %v", cmd.AllowedTools)
	}
	if cmd.ArgumentHint != "[package]" {
		t.Errorf("argument-hint = %q", cmd.ArgumentHint)
	}
	if !strings.Contains(cmd.Template, "{{args}}") {
		t.Errorf("template missing {{args}}: %q", cmd.Template)
	}
}

func TestParseBytes_NameFromFilename(t *testing.T) {
	t.Parallel()
	body := `---
description: "Ship it"
---
Deploy now.
`
	cmd, err := customcmd.ParseBytes([]byte(body), "/proj/.ulmi/commands/ship.md")
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	if cmd.Name != "ship" {
		t.Errorf("name = %q, want ship", cmd.Name)
	}
}

func TestParseBytes_MissingFrontmatter(t *testing.T) {
	t.Parallel()
	_, err := customcmd.ParseBytes([]byte("no frontmatter"), "bad.md")
	if err == nil {
		t.Fatal("expected error for missing frontmatter")
	}
}

func TestExpand_ArgsSubstitution(t *testing.T) {
	t.Parallel()
	out, err := customcmd.Expand("test {{args}} and $ARGUMENTS", "./pkg", ".")
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	want := "test ./pkg and ./pkg"
	if out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestExpand_ShellInjection(t *testing.T) {
	t.Parallel()
	out, err := customcmd.Expand("value=!`echo hello`", "", ".")
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if out != "value=hello" {
		t.Errorf("got %q, want value=hello", out)
	}
}

func TestExpand_ShellFailure(t *testing.T) {
	t.Parallel()
	out, err := customcmd.Expand("value=!`false`", "", ".")
	if err == nil {
		t.Fatal("expected shell error")
	}
	if !strings.Contains(out, "[error:") {
		t.Errorf("output = %q, want error placeholder", out)
	}
}

func TestExpand_EmptyTemplate(t *testing.T) {
	t.Parallel()
	out, err := customcmd.Expand("", "args", ".")
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if out != "" {
		t.Errorf("got %q, want empty", out)
	}
}

func TestExpandContext_Canceled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := customcmd.ExpandContext(ctx, "value=!`sleep 30`", "", ".")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ExpandContext: %v, want context.Canceled", err)
	}
}

func TestLoadDir_FlatMarkdown(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "review.md"), []byte(`---
description: Review changes
---
Review the code.
`), 0o644); err != nil {
		t.Fatal(err)
	}

	cmds, warns := customcmd.LoadDir(dir)
	if len(warns) != 0 {
		t.Fatalf("warnings: %v", warns)
	}
	if len(cmds) != 1 || cmds[0].Name != "review" {
		t.Fatalf("cmds = %+v", cmds)
	}
}

func TestLoadDir_SkipsNonMarkdown(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmds, warns := customcmd.LoadDir(dir)
	if len(cmds) != 0 || len(warns) != 0 {
		t.Fatalf("cmds=%v warns=%v", cmds, warns)
	}
}

func TestLoadDir_MissingDir(t *testing.T) {
	t.Parallel()
	cmds, warns := customcmd.LoadDir("/nonexistent/commands")
	if cmds != nil || len(warns) != 0 {
		t.Fatalf("cmds=%v warns=%v", cmds, warns)
	}
}

func TestLoadFromDirs_PriorityOverride(t *testing.T) {
	t.Parallel()
	low := t.TempDir()
	high := t.TempDir()

	writeCmd(t, low, "deploy.md", `---
description: low
---
low`)
	writeCmd(t, high, "deploy.md", `---
description: high
---
high`)

	cmds, warns := customcmd.LoadFromDirs([]string{low, high})
	if len(warns) != 0 {
		t.Fatalf("warnings: %v", warns)
	}
	if len(cmds) != 1 {
		t.Fatalf("cmds = %+v", cmds)
	}
	if cmds[0].Description != "high" {
		t.Errorf("description = %q, want high", cmds[0].Description)
	}
}

func TestLoadFromDirs_MultiSourceDirs(t *testing.T) {
	t.Parallel()
	project := t.TempDir()
	global := t.TempDir()

	writeCmd(t, global, "global-cmd.md", `---
description: global
---
global`)
	writeCmd(t, project, "project-cmd.md", `---
description: project
---
project`)

	cmds, _ := customcmd.LoadFromDirs([]string{global, project})
	if len(cmds) != 2 {
		t.Fatalf("cmds = %+v", cmds)
	}
}

func TestCommandDirs_IncludesStandardPaths(t *testing.T) {
	t.Parallel()
	project := t.TempDir()
	mustMkdir(t, filepath.Join(project, ".git"))
	mustMkdir(t, filepath.Join(project, ".ulmi", "commands"))
	mustMkdir(t, filepath.Join(project, ".cursor", "commands"))
	mustMkdir(t, filepath.Join(project, ".claude", "commands"))
	mustMkdir(t, filepath.Join(project, ".opencode", "commands"))

	dirs := customcmd.CommandDirs(project)
	wantSuffixes := []string{
		".claude/commands",
		".cursor/commands",
		".opencode/commands",
		".ulmi/commands",
	}
	for _, suffix := range wantSuffixes {
		if !containsDirSuffix(dirs, suffix) {
			t.Errorf("CommandDirs missing %q in %v", suffix, dirs)
		}
	}
}

func writeCmd(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func containsDirSuffix(dirs []string, suffix string) bool {
	for _, d := range dirs {
		if strings.HasSuffix(filepath.ToSlash(d), suffix) {
			return true
		}
	}
	return false
}
