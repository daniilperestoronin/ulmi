// Package turn owns the in-flight agent loop: stream buffers, send queue,
// per-turn tool trackers, and tool-batch execution. App holds *Turn and
// applies chrome from Outcome; this package must not import views.
package turn

import (
	"context"
	"log/slog"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// Turn owns the in-flight agent loop: stream buffers, send queue, per-turn
// tool trackers, and tool-batch execution. App holds *Turn (never nil after New).
// Mutate fields through the pointer; do not replace a.turn. TUI-specific chrome
// (chat, spinner, confirm) stays on App; DecideNext / AfterToolRound stay in
// internal/agent.
type Turn struct {
	Stream      *Stream
	Queue       Queue
	ReadTracker *tool.ReadTracker
	CallCache   *tool.CallCache
	// ToolExecEvents is the in-flight tool-batch listen channel (one batch).
	ToolExecEvents <-chan tea.Msg
	// ID is the current user-turn identifier mixed into stream ctx log attrs.
	// One user prompt (including its tool loop) shares this value; Start
	// allocates a new one. Stored as a string, not a context.Context.
	ID            string
	StartedAt     time.Time
	EndLogged     bool
	EndErr        error
	UsageFinished bool
	// customAllowedToolsRestore restores agent AllowedTools after a custom
	// slash command that temporarily restricted tools for one turn.
	CustomAllowedToolsRestore   []string
	CustomAllowedToolsRestoreOn bool
	CustomAllowedToolsWasNil    bool
	// PendingSubagentResume wakes the parent LLM after a bg wave finishes.
	PendingSubagentResume string
}

// New returns a Turn with an empty stream state. App holds the pointer for the process lifetime.
func New() *Turn {
	return &Turn{Stream: newStream()}
}

// Busy reports whether a stream or tool batch is in flight.
func (t *Turn) Busy() bool {
	if t == nil || t.Stream == nil {
		return false
	}
	return agentBusy(t.Stream.Streaming, t.Stream.ToolRunning, t.Stream.ToolRunningSoft)
}

// Cancel stops the in-flight provider stream, if any.
func (t *Turn) Cancel() {
	if t == nil || t.Stream == nil || t.Stream.Stop == nil {
		return
	}
	t.Stream.Stop()
}

// Begin marks the LLM stream as in flight and clears pending token buffers.
func (t *Turn) Begin() {
	t.Stream.ThinkSplit.Reset()
	t.Stream.PendingText = ""
	t.Stream.PendingThinking = ""
	t.Stream.Streaming = true
}

// ResetForNew clears agent-loop counters when the user starts a fresh session.
func (t *Turn) ResetForNew() {
	if t == nil || t.Stream == nil {
		return
	}
	t.Stream.AgentLoop.Reset()
	t.Stream.CompactFailures = 0
}

// ResetTrackers allocates a fresh read tracker, call cache, and agent loop state.
func (t *Turn) ResetTrackers() {
	t.ReadTracker = tool.NewReadTracker()
	t.CallCache = tool.NewCallCache()
	t.Stream.AgentLoop.Reset()
}

// Start resets per-turn trackers, allocates a turn_id, and opens the next LLM stream.
func (t *Turn) Start(parent context.Context, provider llm.Provider, req *llm.Request) tea.Cmd {
	t.ID = logger.NewTurnID()
	t.StartedAt = time.Now()
	t.EndLogged = false
	t.EndErr = nil
	t.UsageFinished = false
	t.ResetTrackers()
	t.Begin()
	cmd := t.OpenStream(parent, provider, req)
	t.logTurnStart()
	return cmd
}

// BeginTools marks a tool batch as in flight and stops the LLM stream flag.
func (t *Turn) BeginTools() {
	t.Stream.ToolRunning = true
	t.Stream.ToolRunningSoft = false
	t.Stream.Streaming = false
}

// EndTools clears tool-batch busy flags after results land.
func (t *Turn) EndTools() {
	t.Stream.ToolRunning = false
	t.Stream.ToolRunningSoft = false
}

// QueueResume stores a parent-wake payload from a finished background wave.
func (t *Turn) QueueResume(notify string) {
	if t == nil {
		return
	}
	notify = strings.TrimSpace(notify)
	if notify == "" {
		return
	}
	t.PendingSubagentResume = notify
}

// ClearResume drops a pending parent-wake payload.
func (t *Turn) ClearResume() {
	if t == nil {
		return
	}
	t.PendingSubagentResume = ""
}

// TakeResume returns a pending parent-wake payload when the agent loop is idle.
func (t *Turn) TakeResume() (string, bool) {
	if t == nil || t.Stream == nil {
		return "", false
	}
	notify := strings.TrimSpace(t.PendingSubagentResume)
	if notify == "" || t.Stream.Streaming || t.Stream.ToolRunning {
		return "", false
	}
	t.PendingSubagentResume = ""
	return notify, true
}

// OpenStream stores a cancel scope and returns a cmd that opens Provider.Stream.
// turn_id is mixed onto the stream ctx so tool-round reopenings keep the same
// user-turn identity without storing a context.Context on Turn.
func (t *Turn) OpenStream(parent context.Context, provider llm.Provider, req *llm.Request) tea.Cmd {
	if t.ID != "" {
		parent = logger.WithAttrs(parent, slog.String(logger.AttrTurnID, t.ID))
	}
	ctx, cancel := context.WithCancel(parent)
	t.Stream.Ctx = ctx
	t.Stream.Stop = cancel
	return func() tea.Msg {
		iter, err := provider.Stream(ctx, req)
		if err != nil {
			cancel()
			return StreamErrMsg{Err: err}
		}
		return StreamOpenedMsg{Iter: iter}
	}
}
