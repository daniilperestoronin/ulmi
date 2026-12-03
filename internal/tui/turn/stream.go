package turn

import (
	"context"
	"slices"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/llm/thinkparse"
)

// Stream groups the in-flight LLM stream, tool-run flags, and loop /
// compact counters so App copies stay cheap.
//
// Turn holds *Stream (never nil after New). Mutate fields through the
// pointer; do not replace t.Stream.
//
// PendingText/PendingThinking coalesce streamed tokens between renders. Each
// token would otherwise trigger a full chat rebuild; instead tokens buffer
// here and flush on the spinner tick (~10 Hz) or when the stream settles, so
// the O(transcript) refresh runs a handful of times per second, not per token.
//
// Plain strings (not strings.Builder): App.Update is a value receiver, so
// Bubble Tea copies App between messages. A non-empty Builder must not be
// copied by value — that panics at the next WriteString. Holding these
// strings on a pointer-held struct keeps the buffers aliased across copies.
type Stream struct {
	Streaming       bool
	ToolRunning     bool
	ToolRunningSoft bool
	Iter            llm.StreamIterator
	// Ctx is the cancel scope of the in-flight LLM stream. It is not
	// request-scoped storage on a library type: Bubble Tea copies App by
	// value, and tea.Cmds close over this context so Esc/Ctrl+C can stop
	// the current provider call. Prefer Stream.Stop to cancel; Ctx is
	// only passed into Cmds that outlive the Update that started them.
	Ctx  context.Context
	Stop context.CancelFunc

	CompactFailures int
	AgentLoop       agent.LoopState
	// Compacting guards against launching a second auto-compact while one is
	// still in flight (the LLM summarisation runs asynchronously).
	Compacting bool

	// PendingAssistantText holds the assistant's streamed reasoning text
	// when the response ends with tool calls. It is saved to history in
	// handleToolResults so the model retains its own context across turns.
	PendingAssistantText string

	// ThinkSplit separates inline think blocks from visible reply text
	// for providers that embed reasoning in the content stream (e.g. Ollama/Qwen).
	ThinkSplit thinkparse.Splitter

	PendingText     string
	PendingThinking string
}

// newStream allocates empty stream / loop runtime. New always uses this
// so Turn.Stream is never nil after construction.
func newStream() *Stream {
	return &Stream{}
}

// AppendToken coalesces a streamed token into the pending buffers.
func (s *Stream) AppendToken(token string, isThinking, showThinking bool, thinkingBudget int) {
	if s == nil || token == "" {
		return
	}
	if isThinking {
		if showThinking {
			s.PendingThinking += token
		}
		return
	}
	if thinkingBudget > 0 {
		s.PendingText += token
		return
	}
	thinking, text := s.ThinkSplit.Push(token)
	if thinking != "" && showThinking {
		s.PendingThinking += thinking
	}
	if text != "" {
		s.PendingText += text
	}
}

// TakePending drains coalesced stream buffers. Callers paint them onto chat.
func (s *Stream) TakePending() (thinking, text string) {
	if s == nil {
		return "", ""
	}
	thinking, text = s.PendingThinking, s.PendingText
	s.PendingThinking, s.PendingText = "", ""
	return thinking, text
}

// Close stops the in-flight iterator and clears stream cancel state.
func (s *Stream) Close() {
	if s == nil {
		return
	}
	s.Streaming = false
	if s.Iter != nil {
		_ = s.Iter.Close() // stream iterator; close error is not actionable
		s.Iter = nil
	}
	if s.Stop != nil {
		s.Stop()
		s.Stop = nil
	}
	s.Ctx = nil
}

// CaptureCustomTools snapshots AllowedTools before a one-turn override.
func (t *Turn) CaptureCustomTools(current []string) {
	if t == nil || t.CustomAllowedToolsRestoreOn {
		return
	}
	t.CustomAllowedToolsWasNil = current == nil
	t.CustomAllowedToolsRestore = slices.Clone(current)
	t.CustomAllowedToolsRestoreOn = true
}

// TakeCustomToolsRestore undoes a one-turn allowed-tools override.
func (t *Turn) TakeCustomToolsRestore() (tools []string, wasNil bool, ok bool) {
	if t == nil || !t.CustomAllowedToolsRestoreOn {
		return nil, false, false
	}
	tools = t.CustomAllowedToolsRestore
	wasNil = t.CustomAllowedToolsWasNil
	t.CustomAllowedToolsRestore = nil
	t.CustomAllowedToolsRestoreOn = false
	t.CustomAllowedToolsWasNil = false
	return tools, wasNil, true
}
