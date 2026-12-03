// Package tool defines the Tool interface and supporting types used by the
// agent to execute actions (read, write, edit files, run commands, etc.).
package tool

import (
	"context"
	"encoding/json"
	"io"
)

// Tool is a capability the agent can invoke.
// Each Tool maps to a function definition sent to the LLM.
type Tool interface {
	// Name is the unique identifier used in tool_call requests.
	Name() string

	// Description is the human/model-readable explanation of what the tool does.
	Description() string

	// Schema returns a JSON Schema object describing the tool's parameters.
	// The schema is embedded verbatim in the LLM tool definition.
	Schema() json.RawMessage

	// Run executes the tool with the given JSON-encoded parameters.
	// Returns the result as a plain-text string to be fed back to the model.
	Run(ctx context.Context, params json.RawMessage) (string, error)
}

// StreamIO carries the I/O handles that a StreamingTool uses to communicate
// with the TUI in real time.
type StreamIO struct {
	// OnOutput is called with each chunk of output produced by the process.
	// Implementations must be safe for concurrent use.
	OnOutput func(chunk string)

	// OnStarted is called once the child process has been started, passing
	// its PID. The TUI uses this to send signals (e.g. SIGINT) directly to
	// the process group when the user presses Ctrl+C.
	OnStarted func(pid int)

	// Stdin is an optional reader connected to user keyboard input.
	// When nil, the process receives no interactive input.
	Stdin io.Reader
}

// StreamingTool extends Tool with the ability to stream output incrementally
// while the command is still running. Tools that implement this interface
// (e.g. bash) allow the TUI to display real-time output and accept
// interactive user input via StreamIO.Stdin.
//
// The regular Run method remains available as a fallback for non-interactive
// callers (headless engine, tests).
type StreamingTool interface {
	Tool

	// RunStream executes the tool and streams output via sio.OnOutput.
	// The returned string is the full accumulated output for the LLM history.
	RunStream(ctx context.Context, params json.RawMessage, sio StreamIO) (string, error)
}

// Result holds the outcome of executing a single tool call.
type Result struct {
	// CallID corresponds to llm.ToolCall.ID so the LLM can correlate responses.
	CallID   string
	ToolName string
	Output   string // plain-text result (or error description)
	IsError  bool
	// Denied is true when a PermissionChecker rejected the call before Run.
	Denied bool
}
