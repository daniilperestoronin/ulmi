package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	tuilist "github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

func appWithModelsAndConfirm() App {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.width = 80
	app.height = 24
	picker := tuilist.NewModelsModel([]llm.ModelInfo{
		{ID: "ollama/qwen3", Provider: "ollama", Name: "qwen3"},
	}, nil, "ollama/qwen3")
	picker.SetSize(80, 24)
	app.overlay.OpenModels(picker)
	app.overlay.OpenConfirm(strip.NewConfirmModel("bash", "echo unique-confirm-subject", 0, 80))
	return app.relayout()
}

func firstCmdMsg(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected a command")
	}
	return cmd()
}

func TestApp_HandleKey_ModelsBeatsPendingConfirm(t *testing.T) {
	app := appWithModelsAndConfirm()

	content := app.View().Content
	if !strings.Contains(content, "ollama/qwen3") {
		t.Fatalf("models window missing from view:\n%s", content)
	}
	if strings.Contains(content, "Permission Required") {
		t.Fatal("confirm strip must not paint while a window is open")
	}

	_, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	msg := firstCmdMsg(t, cmd)
	sel, ok := msg.(tuilist.ModelSelectedMsg)
	if !ok {
		t.Fatalf("enter produced %T, want ModelSelectedMsg (confirm stole the key?)", msg)
	}
	if sel.ModelID != "ollama/qwen3" {
		t.Fatalf("selected %q", sel.ModelID)
	}
	if !app.overlay.ShowConfirm {
		t.Fatal("selecting a model must not dismiss pending confirm")
	}

	_, cmd = app.Update(tea.KeyPressMsg{Code: tea.KeyEscape, Text: "esc"})
	msg = firstCmdMsg(t, cmd)
	if _, ok := msg.(tuilist.ModelPickerClosedMsg); !ok {
		t.Fatalf("esc produced %T, want ModelPickerClosedMsg", msg)
	}

	m, _ := app.Update(tuilist.ModelPickerClosedMsg{})
	app = m.(App)
	if app.overlay.Showing(tuioverlay.Models) {
		t.Fatal("ModelPickerClosedMsg must close models")
	}
	if !app.overlay.ShowConfirm {
		t.Fatal("confirm must remain after closing the window")
	}
	if !strings.Contains(app.View().Content, "Permission Required") {
		t.Fatal("confirm strip must be visible after closing the window")
	}
}

func TestApp_HandleKey_ConfirmWhenNoWindow(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.width = 80
	app.height = 24
	app.overlay.OpenConfirm(strip.NewConfirmModel("bash", "echo unique-confirm-subject", 0, 80))
	app = app.relayout()

	if !strings.Contains(app.View().Content, "Permission Required") {
		t.Fatal("confirm strip must paint in agent chat")
	}

	_, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	msg := firstCmdMsg(t, cmd)
	if _, ok := msg.(strip.ConfirmApprovedMsg); !ok {
		t.Fatalf("enter produced %T, want ConfirmApprovedMsg", msg)
	}
}

func TestApp_HandleKey_HelpOverModelsPopsOne(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.width = 80
	app.height = 24
	picker := tuilist.NewModelsModel([]llm.ModelInfo{
		{ID: "ollama/qwen3", Provider: "ollama", Name: "qwen3"},
	}, nil, "ollama/qwen3")
	picker.SetSize(80, 24)
	app.overlay.OpenModels(picker)
	app.overlay.OpenConfirm(strip.NewConfirmModel("bash", "echo unique-confirm-subject", 0, 80))
	m, _ := openHelp(app)
	app = m.(App)
	app = app.relayout()

	content := app.View().Content
	if !strings.Contains(content, "Keybindings") {
		t.Fatalf("help window missing from view:\n%s", content)
	}
	if strings.Contains(content, "Select a model") {
		t.Fatal("models must not paint while help is on top")
	}
	if strings.Contains(content, "Permission Required") {
		t.Fatal("confirm strip must not paint while a window is open")
	}

	_, cmd := app.Update(tea.KeyPressMsg{Code: tea.KeyEscape, Text: "esc"})
	msg := firstCmdMsg(t, cmd)
	if _, ok := msg.(tuilist.HelpClosedMsg); !ok {
		t.Fatalf("esc produced %T, want HelpClosedMsg (models or confirm stole the key?)", msg)
	}

	m, _ = app.Update(tuilist.HelpClosedMsg{})
	app = m.(App)
	if app.overlay.Showing(tuioverlay.Help) {
		t.Fatal("HelpClosedMsg must close help")
	}
	if !app.overlay.Showing(tuioverlay.Models) {
		t.Fatal("models must remain under help")
	}
	if !app.overlay.ShowConfirm {
		t.Fatal("confirm must remain pending")
	}
	content = app.View().Content
	if strings.Contains(content, "Keybindings") {
		t.Fatal("help must not paint after pop")
	}
	if !strings.Contains(content, "Select a model") {
		t.Fatal("models must paint after help pops")
	}
	if strings.Contains(content, "Permission Required") {
		t.Fatal("confirm strip must wait until every window is closed")
	}
}
