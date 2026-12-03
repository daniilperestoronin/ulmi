package turn

import (
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
)

// OnStreamDone applies agent.DecideNext and returns one outcome. App flushes
// token buffers and records usage before this call; chrome stays on App.
func (t *Turn) OnStreamDone(in StreamDoneInput) (Outcome, tea.Cmd) {
	next, err := agent.DecideNext(in.ToolCalls, in.ToolsAttached, in.WrapUp)
	if err != nil {
		t.NoteEndErr(err)
		return Outcome{Kind: OutcomeError, Err: err}, nil
	}
	if next == agent.NextTools {
		t.Stream.PendingAssistantText = in.AssistantText
		return t.HandleToolCalls(in.ToolCalls, in.Eval), nil
	}
	return Outcome{
		Kind: OutcomeTurnStop,
		Assistant: llm.Message{
			Role:    llm.RoleAssistant,
			Content: in.AssistantText,
		},
	}, nil
}

// OnToolsDone runs AfterToolRound on an App-owned history snapshot. Chrome
// (endToolRun, file cards, tool-role history) stays on App before this call.
func (t *Turn) OnToolsDone(in ToolsDoneInput) (Outcome, tea.Cmd) {
	history, err := agent.AfterToolRound(in.History, &t.Stream.AgentLoop, nil)
	if err != nil {
		t.NoteEndErr(err)
		return Outcome{Kind: OutcomeError, Err: err, History: history}, nil
	}
	return Outcome{Kind: OutcomeContinueStream, History: history, Reopen: true}, nil
}
