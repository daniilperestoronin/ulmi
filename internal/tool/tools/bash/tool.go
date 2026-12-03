// Package bash implements the "bash" tool that executes shell commands.
//
// It implements both tool.Tool (synchronous, for headless use) and
// tool.StreamingTool (PTY-based, for real-time TUI output with interactive
// input support).
package bash

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/creack/pty"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

//go:embed description.md
var description string

const (
	toolName = "bash"

	// defaultTimeout is the hard timeout for synchronous (headless) execution.
	defaultTimeout = 30 * time.Second

	// defaultStreamTimeout is the timeout for interactive PTY execution.
	// Much higher because the user sees real-time output and can interrupt
	// with Ctrl+C at any time.
	defaultStreamTimeout = 600 * time.Second // 10 minutes
	maxTimeoutSeconds    = 86400
	userShell            = "/bin/sh"

	// gracePeriod is the time to wait between SIGTERM and SIGKILL during
	// graceful shutdown.
	gracePeriod = 2 * time.Second

	schema = `{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"command": {
				"type": "string",
				"minLength": 1,
				"description": "Shell command to execute via /bin/sh -c."
			},
			"timeout": {
				"type": "integer",
				"minimum": 1,
				"maximum": 86400,
				"description": "Timeout in seconds. Defaults to 30 for headless, 600 for interactive."
			},
			"working_dir": {
				"type": "string",
				"minLength": 1,
				"description": "Working directory for the command. Defaults to the workspace root."
			}
		},
		"required": ["command"]
	}`
)

// Compile-time interface checks.
var (
	_ tool.Tool          = (*Tool)(nil)
	_ tool.StreamingTool = (*Tool)(nil)
)

// Tool implements the "bash" shell-execution capability.
type Tool struct {
	description string
}

// New creates a bash Tool.
func New() *Tool {
	return &Tool{description: tool.MustRenderDescription(description, map[string]string{
		"shell":               "/bin/sh -c",
		"headless_timeout":    strconv.Itoa(int(defaultTimeout / time.Second)),
		"interactive_timeout": strconv.Itoa(int(defaultStreamTimeout / time.Second)),
		"max_bytes":           strconv.Itoa(tool.DefaultBashModelOutputBytes),
	})}
}

// Name returns the tool identifier.
func (Tool) Name() string { return toolName }

// Schema returns the JSON schema for the tool arguments.
func (Tool) Schema() json.RawMessage { return json.RawMessage(schema) }

// Description returns the tool description shown to the model.
func (t Tool) Description() string { return t.description }

type params struct {
	Command    string `json:"command"`
	Timeout    int    `json:"timeout"`
	WorkingDir string `json:"working_dir"`
}

func parseParams(raw json.RawMessage, fallback time.Duration) (params, time.Duration, error) {
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, 0, fmt.Errorf("invalid params: %w", err)
	}
	if p.Command == "" {
		return p, 0, fmt.Errorf("command is required")
	}
	if p.Timeout > maxTimeoutSeconds {
		return p, 0, fmt.Errorf("timeout must not exceed %d seconds", maxTimeoutSeconds)
	}
	timeout := time.Duration(p.Timeout) * time.Second
	if p.Timeout <= 0 {
		timeout = fallback
	}
	return p, timeout, nil
}

// resolveWorkingDir picks the command directory: explicit working_dir when set,
// otherwise the workspace from ctx (falling back to process cwd).
//
// Bash is not path-confined: absolute working_dir values are allowed so the
// user can run commands outside the project. The safety gate is permission
// Ask (defaultLevel), not ConfinePath.
func resolveWorkingDir(ctx context.Context, workingDir string) string {
	if workingDir != "" {
		return tool.ResolvePath(ctx, workingDir)
	}
	return tool.WorkspaceFromContext(ctx)
}

// Run executes p.Command synchronously and returns combined stdout/stderr.
// Non-zero exit codes are surfaced in the output text; only hard failures
// (timeout, OS error) are returned as Go errors.
func (Tool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	p, timeout, err := parseParams(raw, defaultTimeout)
	if err != nil {
		return "", err
	}

	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := shellCommand(cmdCtx, p.Command)
	cmd.Dir = resolveWorkingDir(ctx, p.WorkingDir)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()

	var out string
	if stdout.Len() > 0 {
		out = stdout.String()
	}
	if stderr.Len() > 0 {
		if out != "" {
			out += "\n[stderr]\n" + stderr.String()
		} else {
			out = "[stderr]\n" + stderr.String()
		}
	}

	if runErr != nil {
		if cmdCtx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("command timed out after %ds: %q", timeout/time.Second, p.Command)
		}
		exitLine := fmt.Sprintf("\n[exit: %v]", runErr)
		if out == "" {
			return exitLine, nil
		}
		return out + exitLine, nil
	}

	if out == "" {
		return "(no output)", nil
	}
	return out, nil
}

func copyStreamChunks(r io.Reader, sio tool.StreamIO, mu *sync.Mutex, buf *strings.Builder) {
	chunk := make([]byte, 4096)
	for {
		n, readErr := r.Read(chunk)
		if n > 0 {
			s := string(chunk[:n])
			mu.Lock()
			buf.WriteString(s)
			mu.Unlock()
			if sio.OnOutput != nil {
				sio.OnOutput(s)
			}
		}
		if readErr != nil {
			return
		}
	}
}

type streamWait struct {
	Err       error
	TimedOut  bool
	Cancelled bool
}

func watchTimeout(ctx context.Context, cmd *exec.Cmd, timeout time.Duration, waitDone <-chan error) streamWait {
	var w streamWait
	select {
	case w.Err = <-waitDone:
	case <-time.After(timeout):
		w.TimedOut = true
		w.Err = gracefulKill(cmd, waitDone)
	case <-ctx.Done():
		w.Cancelled = true
		w.Err = gracefulKill(cmd, waitDone)
	}
	return w
}

func finishStreamOutput(output string, w streamWait, timeout time.Duration, sio tool.StreamIO) (string, error) {
	if w.TimedOut {
		marker := fmt.Sprintf("\n[timed out after %ds]", timeout/time.Second)
		if sio.OnOutput != nil {
			sio.OnOutput(marker)
		}
		return output + marker, nil
	}
	if w.Cancelled {
		return output + "\n[cancelled]", nil
	}
	if w.Err != nil {
		return output + fmt.Sprintf("\n[exit: %v]", w.Err), nil
	}
	if output == "" {
		return "(no output)", nil
	}
	return output, nil
}

func drainPTY(ptmx io.ReadWriteCloser, sio tool.StreamIO) (<-chan struct{}, func() string) {
	var (
		mu  sync.Mutex
		buf strings.Builder
	)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		copyStreamChunks(ptmx, sio, &mu, &buf)
	}()
	if sio.Stdin != nil {
		go func() {
			_, _ = io.Copy(ptmx, sio.Stdin)
		}()
	}
	return readDone, func() string {
		mu.Lock()
		defer mu.Unlock()
		return buf.String()
	}
}

func startPTY(cmd *exec.Cmd) (io.ReadWriteCloser, error) {
	f, err := pty.Start(cmd)
	if err != nil {
		return nil, fmt.Errorf("start pty: %w", err)
	}
	return f, nil
}

// RunStream executes the command inside a pseudo-terminal (PTY) and streams
// output chunks to sio.OnOutput in real time. If sio.Stdin is non-nil,
// user keystrokes are forwarded to the process, enabling interactive input.
//
// Unlike Run, timeouts in RunStream are treated as soft: the accumulated
// output is returned with a [timed out] marker instead of a Go error.
// This lets the model see what happened before deciding on next steps.
//
// Graceful shutdown sequence: SIGTERM -> 2s grace -> SIGKILL.
func (Tool) RunStream(ctx context.Context, raw json.RawMessage, sio tool.StreamIO) (string, error) {
	p, timeout, err := parseParams(raw, defaultStreamTimeout)
	if err != nil {
		return "", err
	}

	// Streaming cancel uses gracefulKill (SIGTERM), not CommandContext SIGKILL.
	cmd := shellCommandNoCtx(ctx, p.Command)
	cmd.Dir = resolveWorkingDir(ctx, p.WorkingDir)
	// pty.Start sets Setsid+Setctty which creates a new session (and
	// process group). No need for Setpgid — it would be redundant.
	cmd.SysProcAttr = &syscall.SysProcAttr{}

	ptmx, ptyErr := startPTY(cmd)
	if ptyErr != nil {
		// PTY unavailable (Docker, sandbox, etc.) — fall back to pipe-based
		// streaming. Interactive input won't work, but output still streams.
		// A fresh cmd is needed because pty.Start may have mutated the
		// original (Stdout/Stdin/Stderr set to the slave PTY fd).
		fallbackCmd := shellCommandNoCtx(ctx, p.Command)
		fallbackCmd.Dir = cmd.Dir
		setFallbackProcessGroup(fallbackCmd)
		return runStreamFallback(ctx, fallbackCmd, timeout, sio)
	}
	defer ptmx.Close() //nolint:errcheck // pty teardown; close error is not actionable

	if sio.OnStarted != nil {
		sio.OnStarted(cmd.Process.Pid)
	}

	readDone, output := drainPTY(ptmx, sio)
	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()
	w := watchTimeout(ctx, cmd, timeout, waitDone)
	<-readDone
	return finishStreamOutput(output(), w, timeout, sio)
}

func drainPipes(stdout, stderr io.Reader, sio tool.StreamIO) (<-chan struct{}, func() string) {
	var (
		mu  sync.Mutex
		buf strings.Builder
	)
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		copyStreamChunks(io.MultiReader(stdout, stderr), sio, &mu, &buf)
	}()
	return readDone, func() string {
		mu.Lock()
		defer mu.Unlock()
		return buf.String()
	}
}

// runStreamFallback is used when PTY is unavailable (e.g. inside Docker or a
// sandbox). It uses stdout/stderr pipes for streaming output. Interactive
// input is not supported in this mode.
func runStreamFallback(ctx context.Context, cmd *exec.Cmd, timeout time.Duration, sio tool.StreamIO) (string, error) {
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", fmt.Errorf("stderr pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("start: %w", err)
	}

	if sio.OnStarted != nil {
		sio.OnStarted(cmd.Process.Pid)
	}

	readDone, output := drainPipes(stdout, stderr, sio)
	waitDone := make(chan error, 1)
	go func() { waitDone <- cmd.Wait() }()
	w := watchTimeout(ctx, cmd, timeout, waitDone)
	<-readDone
	return finishStreamOutput(output(), w, timeout, sio)
}

// shellCommand runs script under /bin/sh -c. The binary is fixed; script is
// the bash-tool payload after the permission gate.
func shellCommand(ctx context.Context, script string) *exec.Cmd {
	return exec.CommandContext(ctx, userShell, "-c", script) //nolint:gosec // G204: /bin/sh is fixed; script is permission-gated
}

// shellCommandNoCtx is the streaming variant: cancel uses gracefulKill
// (SIGTERM) instead of CommandContext's SIGKILL. CommandContext +
// WithoutCancel keeps make security honest without changing kill semantics.
func shellCommandNoCtx(ctx context.Context, script string) *exec.Cmd {
	return exec.CommandContext(context.WithoutCancel(ctx), userShell, "-c", script) //nolint:gosec // G204: /bin/sh is fixed; script is permission-gated
}
