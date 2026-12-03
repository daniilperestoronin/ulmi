package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

func readNextToken(a App) tea.Cmd {
	iter := a.turn.Stream.Iter
	ctx := a.turn.Stream.Ctx
	if ctx == nil {
		ctx = a.Context()
	}
	showThinking := a.showThinking
	return func() tea.Msg {
		if err := ctx.Err(); err != nil {
			return streamErrMsg{Err: err}
		}
		ev, err := iter.Next(ctx)
		if err != nil {
			return streamErrMsg{Err: err}
		}
		switch ev.Type {
		case llm.EventTextDelta:
			return streamTokenMsg{Token: ev.Content}
		case llm.EventThinkingDelta:
			if showThinking {
				return streamTokenMsg{Token: ev.Content, IsThinking: true}
			}
			return streamTokenMsg{}
		case llm.EventToolCallDelta:
			return streamTokenMsg{}
		case llm.EventDone:
			var usage llm.Usage
			if ev.Usage != nil {
				usage = *ev.Usage
			}
			return streamDoneMsg{Usage: usage, ToolCalls: ev.ToolCalls, AssistantText: ev.Content}
		default:
			return streamErrMsg{Err: fmt.Errorf("unexpected stream event: %v", ev.Type)}
		}
	}
}
