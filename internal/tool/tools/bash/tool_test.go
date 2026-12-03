package bash

import (
	"context"
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func skipWithoutUnixShell(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("bash tool requires /bin/sh")
	}
}

func runTool(t *testing.T, p map[string]any) (string, error) {
	t.Helper()
	skipWithoutUnixShell(t)
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return New().Run(context.Background(), raw)
}

func TestBash_Success(t *testing.T) {
	out, err := runTool(t, map[string]any{"command": "echo hello"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "hello") {
		t.Errorf("expected 'hello', got %q", out)
	}
}

func TestBash_Stderr(t *testing.T) {
	out, err := runTool(t, map[string]any{"command": "echo err >&2"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "err") {
		t.Errorf("expected stderr content, got %q", out)
	}
}

func TestBash_NonZeroExit(t *testing.T) {
	out, err := runTool(t, map[string]any{"command": "exit 42"})
	// Non-zero exit should NOT return a Go error — it's in the output.
	if err != nil {
		t.Fatalf("non-zero exit should not return Go error, got: %v", err)
	}
	if !strings.Contains(out, "exit") {
		t.Errorf("expected exit info in output, got %q", out)
	}
}

func TestBash_CombinedOutput(t *testing.T) {
	out, err := runTool(t, map[string]any{
		"command": "echo stdout && echo stderr >&2",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "stdout") {
		t.Errorf("expected stdout in output, got %q", out)
	}
	if !strings.Contains(out, "stderr") {
		t.Errorf("expected stderr in output, got %q", out)
	}
}

func TestBash_Timeout(t *testing.T) {
	_, err := runTool(t, map[string]any{
		"command": "sleep 10",
		"timeout": 1,
	})
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if !strings.Contains(err.Error(), "timed out") {
		t.Errorf("expected 'timed out' in error, got %q", err.Error())
	}
}

func TestBash_WorkingDir(t *testing.T) {
	dir := t.TempDir()
	out, err := runTool(t, map[string]any{
		"command":     "pwd",
		"working_dir": dir,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// The actual path might differ due to symlinks, use os.Lstat to normalise.
	realPath, _ := os.Readlink(dir)
	if realPath == "" {
		realPath = dir
	}
	if !strings.Contains(out, realPath) && !strings.Contains(out, dir) {
		t.Errorf("expected %q in pwd output, got %q", dir, out)
	}
}

func TestBash_DefaultsToWorkspace(t *testing.T) {
	skipWithoutUnixShell(t)
	dir := t.TempDir()
	ctx := tool.WithWorkspace(context.Background(), dir)
	raw, err := json.Marshal(map[string]any{"command": "pwd"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	out, runErr := New().Run(ctx, raw)
	if runErr != nil {
		t.Fatalf("unexpected error: %v", runErr)
	}
	if !strings.Contains(out, dir) {
		t.Fatalf("expected workspace pwd %q, got %q", dir, out)
	}
}

func TestBash_InvalidWorkingDir(t *testing.T) {
	out, err := runTool(t, map[string]any{
		"command":     "echo hi",
		"working_dir": "/nonexistent/path/xyz",
	})
	// Expect either error or non-empty output mentioning the problem.
	if err == nil && !strings.Contains(out, "exit") {
		t.Logf("got output: %q", out)
	}
}

func TestBash_NoOutput(t *testing.T) {
	out, err := runTool(t, map[string]any{"command": "true"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out != "(no output)" {
		t.Errorf("expected '(no output)', got %q", out)
	}
}

func TestBash_RunStreamKeepsFullUIOutput(t *testing.T) {
	skipWithoutUnixShell(t)
	raw, _ := json.Marshal(map[string]any{
		"command": "yes x | dd bs=1024 count=210 2>/dev/null",
		"timeout": 5,
	})
	var streamed strings.Builder
	out, err := New().RunStream(context.Background(), raw, tool.StreamIO{
		OnOutput: func(chunk string) {
			streamed.WriteString(chunk)
		},
	})
	if err != nil {
		t.Fatalf("RunStream: %v", err)
	}
	if streamed.Len() <= tool.DefaultBashModelOutputBytes {
		t.Fatalf(
			"streamed bytes = %d, want > %d",
			streamed.Len(),
			tool.DefaultBashModelOutputBytes,
		)
	}
	if len(out) <= tool.DefaultBashModelOutputBytes {
		t.Fatalf("returned bytes = %d, want full output", len(out))
	}
}

func TestBash_MissingCommand(t *testing.T) {
	_, err := New().Run(context.Background(), json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("expected error for missing command")
	}
}

func TestBash_InvalidJSON(t *testing.T) {
	_, err := New().Run(context.Background(), json.RawMessage(`{bad}`))
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}

func TestBash_MultilineCommand(t *testing.T) {
	out, err := runTool(t, map[string]any{
		"command": "echo line1\necho line2",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "line1") || !strings.Contains(out, "line2") {
		t.Errorf("expected both lines, got %q", out)
	}
}

func TestBash_ContextCancellation(t *testing.T) {
	skipWithoutUnixShell(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	raw, _ := json.Marshal(map[string]any{"command": "sleep 5"})
	_, _ = New().Run(ctx, raw)
	t.Log("Run returned after cancelled context")
}

func TestBash_ToolMetadata(t *testing.T) {
	tool := New()
	if tool.Name() != "bash" {
		t.Errorf("name: want 'bash', got %q", tool.Name())
	}
	desc := tool.Description()
	if desc == "" {
		t.Error("description must not be empty")
	}
	for _, want := range []string{"Do not use `ls`", "`find`", "`tree`", "use `list`"} {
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

func TestShellCommandNoCtx_UsesCommandContextWithoutCancel(t *testing.T) {
	skipWithoutUnixShell(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	cmd := shellCommandNoCtx(ctx, "true")
	if cmd.Err != nil {
		t.Fatalf("cmd.Err = %v", cmd.Err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("Wait after parent ctx cancel: %v (want process to run; cancel is gracefulKill)", err)
	}
}
