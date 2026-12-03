package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

func TestApp_QuestionDialog_ArrowsAndEnterSelect(t *testing.T) {
	app := newQueueTestApp()
	app = applyQuestion(app, questionMsg{Req: permission.QuestionRequest{
		Agent: "implementer",
		Questions: []permission.QuestionItem{{
			Header:   "Question 1",
			Question: "What is the name?",
			Options: []permission.QuestionOption{
				{Label: "MyProject"},
				{Label: "Custom Name"},
			},
		}},
	}})
	if !app.overlay.ShowQuestion {
		t.Fatal("expected question dialog open")
	}

	// ↓ must move option focus, not scroll chat away from the dialog.
	m, _ := app.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	app = m.(App)

	m, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("expected submit cmd after selecting the only question")
	}
	msg := cmd()
	sub, ok := msg.(strip.QuestionSubmittedMsg)
	if !ok {
		t.Fatalf("got %T, want QuestionSubmittedMsg", msg)
	}
	if len(sub.Answers) != 1 || len(sub.Answers[0].Selected) != 1 || sub.Answers[0].Selected[0] != "Custom Name" {
		t.Fatalf("answers=%+v, want Custom Name", sub.Answers)
	}
	_ = m
}
