package tui

import (
	"context"
	"errors"
	"fmt"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	tueturn "github.com/daniilperestoronin/ulmi/internal/tui/turn"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

// updateStreamChain handles the streaming token pipeline up to tool dispatch.
func updateStreamChain(a App, msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case streamOpenedMsg:
		a.turn.Stream.Iter = msg.Iter
		return a, readNextToken(a), true

	case streamTokenMsg:
		appendStreamToken(a, msg)
		return a, readNextToken(a), true

	case streamDoneMsg:
		return handleStreamDone(a, msg)

	case toolsExecutedMsg:
		a.turn.ToolExecEvents = nil
		return handled(handleToolResults(a, msg))
	}
	return a, nil, false
}

// handleStreamDone flushes buffers and usage on App, then maps one
// streamDoneMsg to one OnStreamDone outcome applied by applyTurnOutcome.
var handleStreamDone = func(a App, msg streamDoneMsg) (tea.Model, tea.Cmd, bool) {
	a = flushStreamBuffers(a)
	a = recordStreamUsage(a, msg.Usage)
	out, cmd := a.turn.OnStreamDone(StreamDoneInput{
		Usage:         msg.Usage,
		ToolCalls:     msg.ToolCalls,
		AssistantText: a.chat.LastAssistantText(),
		ToolsAttached: a.deps.tools != nil,
		Eval:          permEval(a),
	})
	switch out.Kind {
	case tueturn.OutcomeNeedTools, tueturn.OutcomeNeedConfirm, tueturn.OutcomeStreamBash:
		a = stripToolCallMarkup(a, msg.AssistantText)
		a.turn.Stream.PendingAssistantText = a.chat.LastAssistantText()
	}
	a, applyCmd := a.applyTurnOutcome(out)
	return a, tea.Batch(cmd, applyCmd), true
}

// updateStreamEnd handles stream errors, retry prompts, the spinner tick, and
// the copied-flash reset.
func updateStreamEnd(a App, msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case streamErrMsg:
		return handleStreamErr(a, msg)

	case strip.RetryConfirmedMsg:
		return handled(handleRetry(a))

	case strip.RetryDismissedMsg:
		a.overlay.CloseRetry()
		a = a.relayout()
		return a, nil, true

	case spinner.TickMsg:
		var cmd tea.Cmd
		a.spinner, cmd = a.spinner.Update(msg)
		// Drain any tokens buffered since the last tick, then advance the frame.
		// Both refresh the chat, so this coalesces streamed output at tick rate.
		a = flushStreamBuffers(a)
		a.status.TickSpinner(a.spinner.View())
		a.chat.TickSpinner(a.spinner.View())
		if a.turn.Stream.Streaming || a.turn.Stream.ToolRunning {
			a = refreshContextUsed(a)
		}
		return a, cmd, true

	case clearCopiedMsg:
		a.status.Copied = false
		return a, nil, true
	}
	return a, nil, false
}

// handleStreamErr ends the stream after a failure, surfacing an interrupt,
// group fallback, or retry prompt as appropriate.
var handleStreamErr = func(a App, msg streamErrMsg) (tea.Model, tea.Cmd, bool) {
	a = flushStreamBuffers(a) // preserve any partial output before ending
	a.turn.NoteEndErr(msg.Err)
	a, saveCmd := finishStream(a)
	if msg.Err == nil {
		return a, saveCmd, true
	}
	if errors.Is(msg.Err, context.Canceled) {
		a = clearSubagentResume(a)
		a.chat.AddMessage("tool", "⊘ interrupted")
		return a, saveCmd, true
	}
	// Try group fallback before surfacing the error to the user.
	if fallback, ok := tryGroupFallback(a, msg.Err); ok {
		return fallback, saveCmd, true
	}
	a.chat.AddMessage("tool", fmt.Sprintf("⚠  Error: %v", msg.Err))
	a, _ = a.applyOverlayOutcome(tuioverlay.RetryErr(msg.Err.Error(), a.width))
	return a, saveCmd, true
}
