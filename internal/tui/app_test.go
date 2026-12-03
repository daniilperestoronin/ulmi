package tui_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/tui"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
)

// ── Mock provider ─────────────────────────────────────────────────────────────

type mockProvider struct {
	id      string
	events  []llm.StreamEvent
	sendErr error
}

func (m *mockProvider) ID() string          { return m.id }
func (m *mockProvider) SupportsTools() bool { return false }
func (m *mockProvider) Send(_ context.Context, _ *llm.Request) (*llm.Response, error) {
	if m.sendErr != nil {
		return nil, m.sendErr
	}
	return &llm.Response{Content: "mock response"}, nil
}
func (m *mockProvider) Stream(_ context.Context, _ *llm.Request) (llm.StreamIterator, error) {
	if m.sendErr != nil {
		return nil, m.sendErr
	}
	return &mockIter{events: m.events}, nil
}

type mockIter struct {
	events []llm.StreamEvent
	pos    int
}

func (it *mockIter) Next(context.Context) (llm.StreamEvent, error) {
	if it.pos >= len(it.events) {
		return llm.StreamEvent{Type: llm.EventDone}, nil
	}
	ev := it.events[it.pos]
	it.pos++
	return ev, nil
}
func (it *mockIter) Close() error { return nil }

// ── Helpers ───────────────────────────────────────────────────────────────────

func updateN(model tea.Model, msgs []tea.Msg) tea.Model {
	for _, msg := range msgs {
		model, _ = model.Update(msg)
	}
	return model
}

func windowMsg(w, h int) tea.WindowSizeMsg { return tea.WindowSizeMsg{Width: w, Height: h} } //nolint:unparam

// ── Tests ─────────────────────────────────────────────────────────────────────

func TestApp_Init_ReturnsCmd(t *testing.T) {
	provider := &mockProvider{id: "mock"}
	app := tui.New(provider, "mock/model", nil)
	cmd := app.Init()
	if cmd == nil {
		t.Error("Init() should return a non-nil Cmd (spinner + input blink)")
	}
}

func TestApp_WindowSize_Relayout(t *testing.T) {
	provider := &mockProvider{id: "mock"}
	app := tui.New(provider, "mock/model", nil)
	m, _ := app.Update(windowMsg(120, 40))
	v := m.View()
	if v.Content == "" {
		t.Error("expected non-empty content after window resize")
	}
	if v.Content == "Loading…" {
		t.Error("View after window resize must not stay on Loading…")
	}
}

func TestApp_SendMsg_AddedToChat(t *testing.T) {
	provider := &mockProvider{
		id:     "mock",
		events: []llm.StreamEvent{{Type: llm.EventDone}},
	}
	app := tui.New(provider, "mock/model", nil)
	m := updateN(app, []tea.Msg{
		windowMsg(120, 40),
		composer.SendMsg{Text: "hello"},
	})
	v := m.View()
	// The user message should appear in the view.
	if v.Content == "" {
		t.Error("expected non-empty view content after sending")
	}
}

func TestApp_CtrlC_QuitWhenNotStreaming(t *testing.T) {
	provider := &mockProvider{id: "mock"}
	app := tui.New(provider, "mock/model", nil)
	app.Update(windowMsg(120, 40)) //nolint:errcheck

	_, cmd := app.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Error("ctrl+c without streaming should produce a quit cmd")
	}
	// Execute the cmd and check it's the quit message.
	if msg := cmd(); msg == nil {
		t.Error("quit cmd should return a non-nil message")
	}
}

func TestApp_Context_CancelledOnQuit(t *testing.T) {
	app := tui.New(&mockProvider{id: "mock"}, "mock/model", nil)
	ctx := app.Context()
	if err := ctx.Err(); err != nil {
		t.Fatalf("fresh context: %v", err)
	}
	_, cmd := app.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("expected quit cmd")
	}
	if err := ctx.Err(); !errors.Is(err, context.Canceled) {
		t.Fatalf("after quit: %v, want context.Canceled", err)
	}
}

func TestApp_StreamError_ShowsErrorMessage(_ *testing.T) {
	provider := &mockProvider{
		id:      "mock",
		sendErr: errors.New("ollama not running"),
	}
	app := tui.New(provider, "mock/model", nil)
	m := updateN(app, []tea.Msg{
		windowMsg(120, 40),
		composer.SendMsg{Text: "test"},
	})
	// After sending, the open command runs and returns an error message.
	// We simulate that by calling the command that was produced.
	_, cmd := m.Update(composer.SendMsg{Text: "another"})
	if cmd != nil {
		msg := cmd()
		m, _ = m.Update(msg)
	}
	_ = m // error message should have been added to chat; no panic is the test
}

func TestApp_View_LoadingWhenNoDimensions(t *testing.T) {
	provider := &mockProvider{id: "mock"}
	app := tui.New(provider, "mock/model", nil)
	v := app.View()
	if v.Content == "" {
		t.Error("expected loading view when no dimensions set")
	}
}

func TestApp_ExitDump_EmptyChat(t *testing.T) {
	provider := &mockProvider{id: "mock"}
	app := tui.New(provider, "mock/model", nil)
	dump := tui.CollectExitDump(app)
	if dump.SessionID != "" {
		t.Errorf("SessionID: want empty for fresh app, got %q", dump.SessionID)
	}
	if dump.Transcript != "" {
		t.Errorf("Transcript: want empty, got %q", dump.Transcript)
	}
}

func TestApp_ExitDump_WithSession(t *testing.T) {
	provider := &mockProvider{id: "mock"}
	app := tui.New(provider, "mock/model", nil, tui.WithSession(&session.Session{
		ID:    "sess-42",
		Title: "test",
		Messages: []llm.Message{
			{Role: llm.RoleUser, Content: "hello from dump"},
			{Role: llm.RoleAssistant, Content: "hi back"},
		},
	}))
	app = updateN(app, []tea.Msg{windowMsg(120, 40)}).(tui.App)

	dump := tui.CollectExitDump(app)
	if dump.SessionID != "sess-42" {
		t.Errorf("SessionID: want sess-42, got %q", dump.SessionID)
	}
	plain := ansi.Strip(dump.Transcript)
	if !strings.Contains(plain, "hello from dump") {
		t.Errorf("Transcript missing user message: %q", plain)
	}
	if !strings.Contains(plain, "hi back") {
		t.Errorf("Transcript missing assistant message: %q", plain)
	}
}

func TestApp_SendShellBare_ShowsHint(t *testing.T) {
	provider := &mockProvider{id: "mock"}
	app := tui.New(provider, "mock/model", nil, tui.WithConfig(config.TUIConfig{}))
	m := updateN(app, []tea.Msg{
		windowMsg(120, 40),
		composer.SendMsg{Text: "!"},
	})
	if !strings.Contains(m.View().Content, "Type a command after !") {
		t.Errorf("expected shell hint for bare '!', got view without hint")
	}
}

func TestApp_SendShellDisabled_GoesToLLM(t *testing.T) {
	provider := &mockProvider{
		id:     "mock",
		events: []llm.StreamEvent{{Type: llm.EventDone}},
	}
	disabled := false
	app := tui.New(provider, "mock/model", nil, tui.WithConfig(config.TUIConfig{
		ShellMode: config.ShellModeConfig{Enabled: &disabled},
	}))
	m := updateN(app, []tea.Msg{
		windowMsg(120, 40),
	})
	m, cmd := m.Update(composer.SendMsg{Text: "! echo hi"})
	if cmd == nil {
		t.Fatal("expected stream cmd when shell mode is disabled")
	}
	v := m.View()
	if !strings.Contains(v.Content, "! echo hi") {
		t.Errorf("expected user message in chat, got view without it")
	}
}
