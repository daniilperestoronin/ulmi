// Package bash owns PTY / "!" shell runtime. App holds *State and applies
// chrome from Outcome; this package must not import parent tui or chat.
// The live terminal widget is internal/tui/ui/strip. PTY paint is a string
// for chat.SetInlineConfirm.
package bash

import (
	"context"
	"io"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/shellsessions"
	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

// Mode distinguishes agent-tool PTY from a user "!" shell.
type Mode int

const (
	// ModeAgent is a bash tool call from the agent loop.
	ModeAgent Mode = iota
	// ModeUser is a user "!" shell.
	ModeUser
)

// State holds PTY / "!" shell runtime so App copies share one object.
// App holds *State (never nil after New). Mutate fields through the
// pointer; do not replace a.bash.
type State struct {
	Terminal *strip.TerminalModel
	// StdinWriter is the write-end of the pipe connected to the PTY stdin.
	StdinWriter io.WriteCloser
	// StdinCh serializes writes to StdinWriter (PipeWriter is not concurrent-safe).
	StdinCh chan []byte
	PID     int
	// Events carries BashOutputMsg / BashDoneMsg from the background goroutine.
	Events <-chan tea.Msg
	// OrigCalls stores the full set of calls for the current agent bash batch.
	OrigCalls []llm.ToolCall
	// OtherCalls holds non-bash calls deferred until after bash finishes.
	OtherCalls []llm.ToolCall
	// PendingResults holds pre-collected results (denied calls).
	PendingResults []tool.Result
	Mode           Mode
	UserCommand    string
	// StreamCtx/Cancel back user "!" shell runs when no agent stream is active.
	StreamCtx    context.Context
	StreamCancel context.CancelFunc
	ShellMgr     *shellsessions.Manager
}

// New allocates empty PTY / "!" runtime. New always uses this so App.bash
// is never nil after construction.
func New() *State {
	return &State{ShellMgr: shellsessions.New()}
}

// Running reports whether a PTY session is in flight.
func (b *State) Running() bool {
	return b != nil && b.Terminal != nil && b.Terminal.IsRunning()
}

// Sessions is the live user/agent shell list for /ps (nil-safe).
func (b *State) Sessions() []shellsessions.Session {
	if b == nil || b.ShellMgr == nil {
		return nil
	}
	return b.ShellMgr.List()
}

// Register starts a tracked /ps session, creating the manager if needed.
func (b *State) Register(id, shell, command string, source shellsessions.Source) {
	if b == nil {
		return
	}
	if b.ShellMgr == nil {
		b.ShellMgr = shellsessions.New()
	}
	b.ShellMgr.Start(id, shell, command, source)
}

// Kill cancels a tracked shell and reports whether the live PTY matches id.
func (b *State) Kill(id string) (livePTY bool) {
	if b == nil {
		return false
	}
	if b.ShellMgr != nil {
		b.ShellMgr.Cancel(id)
	}
	return b.Terminal != nil && b.Terminal.IsRunning() && b.Terminal.CallID() == id
}

// ResetAfterDone clears the in-flight PTY batch (not stdin pipes or mode).
func (b *State) ResetAfterDone() {
	if b == nil {
		return
	}
	b.Terminal = nil
	b.Events = nil
	b.OrigCalls = nil
	b.OtherCalls = nil
	b.PendingResults = nil
	b.PID = 0
}

// Paint returns the terminal view string for chat.SetInlineConfirm.
func (b *State) Paint(th theme.Theme) string {
	if b == nil || b.Terminal == nil {
		return ""
	}
	return b.Terminal.View(th)
}

// StreamContext returns the PTY cancel scope, or fallback if none is live.
func (b *State) StreamContext(fallback context.Context) context.Context {
	if b != nil && b.StreamCtx != nil {
		return b.StreamCtx
	}
	return fallback
}

// DecorateCtx attaches workspace and snapshot to a PTY/tool ctx.
func DecorateCtx(ctx context.Context, dir string, snap *snapshot.Manager) context.Context {
	if dir != "" {
		ctx = tool.WithWorkspace(ctx, dir)
	}
	if snap != nil {
		ctx = snapshot.WithManager(ctx, snap)
	}
	return ctx
}

// AgentStreamCtx is the PTY/tool ctx for an agent bash call.
func AgentStreamCtx(streamCtx, fallback context.Context, dir string, snap *snapshot.Manager) context.Context {
	ctx := streamCtx
	if ctx == nil {
		ctx = fallback
	}
	return DecorateCtx(ctx, dir, snap)
}
