package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	tuilist "github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func TestUpdateFallback_OpenOverlayClaimsMsg(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.width = 80
	app.height = 24
	app.overlay.OpenHelp(tuilist.NewHelpModel(nil))
	m, _ := updateFallback(app, tea.KeyPressMsg{Code: tea.KeyDown, Text: "down"})
	got, ok := m.(App)
	if !ok {
		t.Fatalf("got %T, want App", m)
	}
	if !got.overlay.Showing(tuioverlay.Help) {
		t.Fatal("fallback must keep the open overlay")
	}
}

func TestUpdateFallback_NoOverlayDelegatesToInput(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.width = 80
	app.height = 24
	app = app.relayout()
	m, _ := updateFallback(app, tea.KeyPressMsg{Code: 'z', Text: "z"})
	got, ok := m.(App)
	if !ok {
		t.Fatalf("got %T, want App", m)
	}
	if got.input.Value() != "z" {
		t.Fatalf("input = %q, want z", got.input.Value())
	}
}
