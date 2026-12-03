package perm

import (
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/permission"
)

// QuestionMsg delivers a question-tool prompt to the TUI.
type QuestionMsg struct {
	Req permission.QuestionRequest
}

// AskMsg delivers a background sub-agent permission ask.
type AskMsg struct {
	Req permission.AskRequest
}

// QuestionListenCmd reads the next question-tool request.
func QuestionListenCmd(ch <-chan permission.QuestionRequest) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		req, ok := <-ch
		if !ok {
			return nil
		}
		return QuestionMsg{Req: req}
	}
}

// AskListenCmd reads the next background permission ask.
func AskListenCmd(ch <-chan permission.AskRequest) tea.Cmd {
	if ch == nil {
		return nil
	}
	return func() tea.Msg {
		req, ok := <-ch
		if !ok {
			return nil
		}
		return AskMsg{Req: req}
	}
}
