package composer_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/prompthistory"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
)

func TestInputModel_HistoryUpDown(t *testing.T) {
	nav := prompthistory.NewNavigator()
	nav.SetEntries([]string{"newest", "older"})

	m := composer.NewInputModel()
	m.SetHistoryNavigator(nav)
	m.SetValue("draft")

	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp, Text: "up"})
	if m.Value() != "newest" {
		t.Fatalf("up: got %q, want newest", m.Value())
	}

	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp, Text: "up"})
	if m.Value() != "older" {
		t.Fatalf("up2: got %q, want older", m.Value())
	}

	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown, Text: "down"})
	if m.Value() != "newest" {
		t.Fatalf("down: got %q, want newest", m.Value())
	}

	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyDown, Text: "down"})
	if m.Value() != "draft" {
		t.Fatalf("restore draft: got %q", m.Value())
	}
}

func TestInputModel_HistoryUpEmpty(t *testing.T) {
	nav := prompthistory.NewNavigator()
	nav.SetEntries([]string{"prev"})

	m := composer.NewInputModel()
	m.SetHistoryNavigator(nav)

	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyUp, Text: "up"})
	if m.Value() != "prev" {
		t.Fatalf("got %q, want prev", m.Value())
	}
}

func TestHistorySearchModel_SelectAndCancel(t *testing.T) {
	m := composer.NewHistorySearchModel([]string{"fix auth", "refactor"}, "draft")
	m.SetSize(80, 24)

	m, _ = m.Update(tea.KeyPressMsg{Text: "a", Code: -1})
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	if cmd == nil {
		t.Fatal("enter should select")
	}
	msg := cmd()
	sel, ok := msg.(composer.HistorySearchSelectedMsg)
	if !ok || sel.Text != "fix auth" {
		t.Fatalf("got %#v", msg)
	}

	m = composer.NewHistorySearchModel([]string{"x"}, "draft")
	_, cmd = m.Update(tea.KeyPressMsg{Code: -1, Text: "esc"})
	if _, ok := cmd().(composer.HistorySearchClosedMsg); !ok {
		t.Fatal("esc should close")
	}
	if m.Draft() != "draft" {
		t.Fatalf("draft=%q", m.Draft())
	}
}
