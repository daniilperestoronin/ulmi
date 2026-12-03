package tui_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tui"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	tuilist "github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func TestApp_PublicModel_NewWindowSizeView(t *testing.T) {
	app := tui.New(&mockProvider{id: "mock"}, "mock/model", nil)
	m, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	content := m.View().Content
	if content == "" {
		t.Fatal("View after WindowSizeMsg must not be empty")
	}
	if content == "Loading…" {
		t.Fatal("View after WindowSizeMsg must not stay on Loading…")
	}
}

func TestApp_PublicModel_QuitWhenIdle(t *testing.T) {
	app := tui.New(&mockProvider{id: "mock"}, "mock/model", nil)
	m, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	ctx := app.Context()
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("ctrl+c must produce a quit cmd")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("quit cmd must yield tea.QuitMsg")
	}
	if err := ctx.Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("context after quit: %v", err)
	}
}

func TestApp_PublicModel_SendMockAppearsInChat(t *testing.T) {
	app := tui.New(&mockProvider{
		id:     "mock",
		events: []llm.StreamEvent{{Type: llm.EventDone}},
	}, "mock/model", nil)
	m, _ := app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = m.Update(composer.SendMsg{Text: "hello from mock"})
	if !strings.Contains(m.View().Content, "hello from mock") {
		t.Fatalf("expected user text in chat, got:\n%s", m.View().Content)
	}
}

func TestApp_PublicModel_OverlayOpenCloseViaMsgs(t *testing.T) {
	app := tui.New(&mockProvider{id: "mock"}, "mock/model", nil)
	m, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = m.Update(composer.SendMsg{Text: "/help"})
	content := m.View().Content
	if !strings.Contains(content, "Keybindings") {
		t.Fatalf("expected help overlay after /help, got:\n%s", content)
	}
	m, _ = m.Update(tuilist.HelpClosedMsg{})
	if strings.Contains(m.View().Content, "Keybindings") {
		t.Fatal("HelpClosedMsg must dismiss the help overlay")
	}
}

func TestApp_PublicModel_OverlayStackOpenClose(t *testing.T) {
	app := tui.New(&mockProvider{id: "mock"}, "mock/model", nil)
	m, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})

	m, _ = m.Update(tea.KeyPressMsg{Code: 'x', Mod: tea.ModCtrl})
	m, _ = m.Update(tea.KeyPressMsg{Code: 'h', Text: "h"})
	if !strings.Contains(m.View().Content, "Keybindings") {
		t.Fatalf("leader+h must open help, got:\n%s", m.View().Content)
	}

	m, _ = m.Update(composer.SendMsg{Text: "/model"})
	content := m.View().Content
	if !strings.Contains(content, "Select a model") {
		t.Fatalf("expected models overlay on the stack, got:\n%s", content)
	}
	if strings.Contains(content, "Keybindings") {
		t.Fatal("help must not paint while models is the top overlay")
	}

	m, _ = m.Update(tuilist.ModelPickerClosedMsg{})
	content = m.View().Content
	if strings.Contains(content, "Select a model") {
		t.Fatal("ModelPickerClosedMsg must close the models overlay")
	}
	if !strings.Contains(content, "Keybindings") {
		t.Fatal("help must remain after popping models")
	}

	m, _ = m.Update(tuilist.HelpClosedMsg{})
	if strings.Contains(m.View().Content, "Keybindings") {
		t.Fatal("HelpClosedMsg must close the remaining help overlay")
	}
}
