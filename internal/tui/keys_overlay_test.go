package tui_test

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui"
	tuilist "github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func TestApp_LeaderH_OpensHelpOverlay(t *testing.T) {
	app := tui.New(&mockProvider{id: "mock"}, "mock/model", nil)
	m, _ := app.Update(windowMsg(80, 24))
	got, ok := m.(tui.App)
	if !ok {
		t.Fatalf("model type %T", m)
	}

	m, _ = got.Update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	got, ok = m.(tui.App)
	if !ok {
		t.Fatalf("model type %T", m)
	}
	m, _ = got.Update(tea.KeyPressMsg{Code: 'h', Text: "h"})
	got, ok = m.(tui.App)
	if !ok {
		t.Fatalf("model type %T", m)
	}
	content := got.View().Content
	if !strings.Contains(content, "Help") || !strings.Contains(content, "Keybindings") {
		t.Fatalf("expected help overlay in view, got:\n%s", content)
	}

	m, _ = got.Update(tuilist.HelpClosedMsg{})
	got, ok = m.(tui.App)
	if !ok {
		t.Fatalf("model type %T", m)
	}
	if strings.Contains(got.View().Content, "Keybindings") {
		t.Fatal("HelpClosedMsg must dismiss the help overlay")
	}
}
