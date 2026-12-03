//go:build e2e && !windows

// Package e2e — PTY-based end-to-end tests for the ulmi interactive TUI.
//
// These tests launch the real ulmi binary inside a pseudo-terminal (PTY),
// send keystrokes, and assert on the rendered terminal output.
//
// Tests that need a live Ollama instance call requireOllama(t) and are skipped
// automatically when Ollama is not available.
package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
)

// ── ANSI helpers ──────────────────────────────────────────────────────────────

// ansiRe matches all common ANSI / VT100 escape sequences so we can strip
// them before doing plain-text assertions on PTY output.
var ansiRe = regexp.MustCompile(
	`\x1b(?:` +
		`\[[0-9;?]*[ -/]*[a-zA-Z~@]` + // CSI sequences: ESC [ params [intermediate] final
		`|\][^\x07\x1b]*(?:\x07|\x1b\\)` + // OSC sequences: ESC ] ... BEL or ST
		`|[()][AB012]` + // character-set designations
		`|[=>]` + // keypad application/normal mode
		`|[MDE78]` + // cursor save/restore/scroll
		`)` +
		`|\r`, // bare carriage-return
)

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }

// ── PTY session ───────────────────────────────────────────────────────────────

// ptySession manages a ulmi process running in a pseudo-terminal.
type ptySession struct {
	ptmx *os.File
	cmd  *exec.Cmd

	mu  sync.Mutex
	buf bytes.Buffer
}

// startTUISession launches `ulmi [args...]` inside a PTY (80×24) and starts
// a background goroutine that drains the master side into an internal buffer.
//
// The returned cleanup function kills the process and closes the PTY.
// Always defer it: `defer cleanup()`.
func startTUISession(t *testing.T, env []string, args ...string) (*ptySession, func()) {
	t.Helper()
	return startTUISessionAt(t, "", env, args...)
}

func startTUISessionAt(t *testing.T, dir string, env []string, args ...string) (*ptySession, func()) {
	t.Helper()

	cmd := exec.Command(binaryPath, append([]string{"--trust-project"}, args...)...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = isolatedProcessEnv(t, append([]string{
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		// Prevent Metal GPU issues on macOS (same as run.sh).
		"METAL_DEVICE_WRAPPER_TYPE=disabled",
	}, env...))

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 24, Cols: 80})
	if err != nil {
		t.Fatalf("pty.StartWithSize: %v", err)
	}

	s := &ptySession{ptmx: ptmx, cmd: cmd}

	// Background goroutine: drain PTY master into s.buf.
	go func() {
		chunk := make([]byte, 4096)
		for {
			n, err := ptmx.Read(chunk)
			if n > 0 {
				s.mu.Lock()
				s.buf.Write(chunk[:n])
				s.mu.Unlock()
			}
			if err != nil {
				return // PTY closed or process exited
			}
		}
	}()

	cleanup := func() {
		_ = ptmx.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
	}

	return s, cleanup
}

// send writes raw bytes to the PTY slave (simulates keyboard input).
func (s *ptySession) send(data string) {
	_, _ = s.ptmx.WriteString(data)
}

// output returns the full accumulated PTY output as a string.
func (s *ptySession) output() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// waitForText polls the accumulated output (ANSI-stripped) until `want` is
// found or the deadline expires. Returns true on success.
func (s *ptySession) waitForText(t *testing.T, want string, timeout time.Duration) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if strings.Contains(stripANSI(s.output()), want) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Logf("waitForText(%q) timed out after %s.\nStripped output:\n%s",
		want, timeout, stripANSI(s.output()))
	return false
}

// waitForExit waits up to `timeout` for the process to exit.
func (s *ptySession) waitForExit(timeout time.Duration) error {
	done := make(chan error, 1)
	go func() { done <- s.cmd.Wait() }()

	select {
	case err := <-done:
		return err
	case <-time.After(timeout):
		return fmt.Errorf("process did not exit within %s", timeout)
	}
}

func waitForFileContent(path, want string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)
		if err == nil && string(data) == want {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// tuiEnv returns the env slice that points ulmi at a temp config with the
// E2E model and Ollama base URL.
func tuiEnv(t *testing.T) ([]string, string) {
	t.Helper()
	dir := t.TempDir()
	cfgPath := writeConfig(t, dir, e2eModel())
	return []string{"ULMI_CONFIG=" + cfgPath}, "ollama/" + e2eModel()
}

// ── Tests ─────────────────────────────────────────────────────────────────────

// TestTUI_Launches verifies that the TUI starts without crashing and renders
// its initial layout within a reasonable time.
// Ollama does NOT need to be running: the Ollama provider is always registered
// even when the server is offline.
func TestTUI_Launches(t *testing.T) {
	env, model := tuiEnv(t)

	s, cleanup := startTUISession(t, env, "--model", model)
	defer cleanup()

	// The status bar must render the model name.
	if !s.waitForText(t, model, 10*time.Second) {
		t.Fatalf("TUI did not render model name %q within 10 s", model)
	}
}

// TestTUI_ShowsHints verifies the hints bar is visible at startup.
func TestTUI_ShowsHints(t *testing.T) {
	env, model := tuiEnv(t)

	s, cleanup := startTUISession(t, env, "--model", model)
	defer cleanup()

	// Wait for the initial render.
	s.waitForText(t, model, 10*time.Second) //nolint:errcheck

	// The hints bar must contain the send shortcut.
	if !s.waitForText(t, "enter", 3*time.Second) {
		t.Error("hints bar did not show 'enter' shortcut")
	}
}

// TestTUI_CtrlC_Quits verifies that Ctrl+C exits the TUI cleanly.
func TestTUI_CtrlC_Quits(t *testing.T) {
	env, model := tuiEnv(t)

	s, cleanup := startTUISession(t, env, "--model", model)
	defer cleanup()

	// Wait until TUI is rendered before sending Ctrl+C.
	if !s.waitForText(t, model, 10*time.Second) {
		t.Fatalf("TUI did not render within 10 s")
	}

	// Send Ctrl+C (\x03).
	s.send("\x03")

	if err := s.waitForExit(5 * time.Second); err != nil {
		t.Errorf("TUI did not quit after Ctrl+C: %v", err)
	}
}

// TestTUI_TypeAndSend verifies that user input appears in the chat area after
// pressing Enter. The test does NOT require a live Ollama instance (the LLM
// call will fail, but the user message is added to the UI immediately).
func TestTUI_TypeAndSend(t *testing.T) {
	env, model := tuiEnv(t)

	s, cleanup := startTUISession(t, env, "--model", model)
	defer cleanup()

	// Wait for the TUI to be ready.
	if !s.waitForText(t, model, 10*time.Second) {
		t.Fatalf("TUI did not render within 10 s")
	}

	// Type a message and press Enter to send it.
	const userMsg = "hello from e2e test"
	s.send(userMsg)
	time.Sleep(200 * time.Millisecond) // let keystrokes propagate
	s.send("\r")                       // Enter = send

	// The user message must appear in the chat area.
	if !s.waitForText(t, userMsg, 5*time.Second) {
		t.Errorf("user message %q did not appear in chat", userMsg)
	}
}

// TestTUI_Mock_WriteFileViaToolLoop verifies the complete TUI agent loop:
// prompt, streamed tool call, tool execution, and final model response.
func TestTUI_Mock_WriteFileViaToolLoop(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "tool-output.txt")
	const content = "written by the mock agent\n"

	args, err := json.Marshal(map[string]string{"path": target, "content": content})
	if err != nil {
		t.Fatalf("marshal write arguments: %v", err)
	}
	srv := startMockOpenAI(t, []mockResponse{
		{ToolCalls: []mockToolCall{{ID: "call-write", Function: "write", Args: string(args)}}},
		{Content: "WRITE_COMPLETE"},
	})
	cfgPath := mockConfig(t, dir, srv.URL)
	env := []string{"ULMI_CONFIG=" + cfgPath}
	const model = "openai/gpt-4o-mock"

	s, cleanup := startTUISessionAt(t, dir, env, "--model", model, "--agent", "build")
	defer cleanup()

	// The model label can wrap when the temporary workspace path is long.
	if !s.waitForText(t, "Start a conversation", 10*time.Second) {
		t.Fatal("TUI did not become ready within 10 s")
	}
	s.send("Write the requested test file.")
	time.Sleep(200 * time.Millisecond)
	s.send("\r")

	if s.waitForText(t, "Permission Required", 5*time.Second) {
		s.send("y")
	}
	if !waitForFileContent(target, content, 30*time.Second) {
		data, readErr := os.ReadFile(target)
		t.Fatalf("write tool did not produce %q: content=%q error=%v\nTUI output:\n%s",
			target, data, readErr, stripANSI(s.output()))
	}
	if !s.waitForText(t, "WRITE_COMPLETE", 10*time.Second) {
		t.Error("final model response did not appear after write tool execution")
	}
}

// TestTUI_ReceivesLLMResponse verifies the full send→stream→display flow
// against a live Ollama instance.
func TestTUI_ReceivesLLMResponse(t *testing.T) {
	requireOllama(t)

	env, model := tuiEnv(t)

	s, cleanup := startTUISession(t, env, "--model", model)
	defer cleanup()

	if !s.waitForText(t, model, 10*time.Second) {
		t.Fatalf("TUI did not render within 10 s")
	}

	// Send a simple prompt that any small model can answer.
	s.send("Reply with only the word: pong")
	time.Sleep(200 * time.Millisecond)
	s.send("\r")

	// User message should appear immediately.
	if !s.waitForText(t, "pong", 5*time.Second) {
		t.Log("prompt not visible yet, continuing...")
	}

	// The assistant label must appear once streaming starts.
	if !s.waitForText(t, "Assistant", 60*time.Second) {
		t.Errorf("assistant response did not start within 60 s")
	}
}

// TestTUI_CtrlC_InterruptsStreaming verifies that Ctrl+C during streaming
// stops generation and shows an interruption notice rather than quitting.
func TestTUI_CtrlC_InterruptsStreaming(t *testing.T) {
	requireOllama(t)

	env, model := tuiEnv(t)

	s, cleanup := startTUISession(t, env, "--model", model)
	defer cleanup()

	if !s.waitForText(t, model, 10*time.Second) {
		t.Fatalf("TUI did not render within 10 s")
	}

	// Send a prompt that produces a long response.
	s.send("Count from 1 to 100 slowly")
	time.Sleep(200 * time.Millisecond)
	s.send("\r")

	// Wait for streaming to begin (assistant label appears).
	if !s.waitForText(t, "Assistant", 30*time.Second) {
		t.Fatal("assistant response did not start within 30 s")
	}

	// Interrupt with Ctrl+C while streaming.
	s.send("\x03")

	// The interruption message must appear; the process must NOT exit.
	if !s.waitForText(t, "interrupted", 5*time.Second) {
		// Accept "Error" as well in case the error path triggers.
		if !s.waitForText(t, "Error", 2*time.Second) {
			t.Log("interruption notice not found — process may have quit")
		}
	}

	// Verify the TUI is still running (process has not exited).
	done := make(chan error, 1)
	go func() { done <- s.cmd.Wait() }()
	select {
	case <-done:
		t.Error("TUI exited after Ctrl+C during streaming — expected it to stay open")
	case <-time.After(1 * time.Second):
		// Still running — correct.
	}
}
