package composer_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
)

func TestInputModel_InitialState(t *testing.T) {
	m := composer.NewInputModel()
	if m.Value() != "" {
		t.Errorf("expected empty value, got %q", m.Value())
	}
	if !m.Focused() {
		t.Error("expected input to be focused by default")
	}
}

func TestInputModel_ResetClearsValue(t *testing.T) {
	m := composer.NewInputModel()
	m.SetSize(80, 6)

	// Simulate typing via tea messages.
	msg := tea.KeyPressMsg{Code: 'a', Text: "a"}
	m, _ = m.Update(msg)
	msg2 := tea.KeyPressMsg{Code: 'b', Text: "b"}
	m, _ = m.Update(msg2)

	m.Reset()
	if m.Value() != "" {
		t.Errorf("expected empty value after reset, got %q", m.Value())
	}
}

func typeText(t *testing.T, m composer.InputModel, text string) composer.InputModel {
	t.Helper()
	for _, r := range text {
		m, _ = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

func TestInputModel_Enter_EmitsSendMsg(t *testing.T) {
	m := composer.NewInputModel()
	m.SetSize(80, 6)
	m = typeText(t, m, "hello")

	var sentMsg tea.Msg
	m, cmdFn := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmdFn != nil {
		sentMsg = cmdFn()
	}

	send, ok := sentMsg.(composer.SendMsg)
	if !ok {
		t.Fatalf("expected SendMsg, got %T (%v)", sentMsg, sentMsg)
	}
	if send.Text != "hello" {
		t.Errorf("expected text 'hello', got %q", send.Text)
	}
	// Input should be cleared after send.
	if m.Value() != "" {
		t.Errorf("expected empty value after send, got %q", m.Value())
	}
}

func TestInputModel_CtrlEnter_InsertsNewline(t *testing.T) {
	m := composer.NewInputModel()
	m.SetSize(80, 6)
	m = typeText(t, m, "line1")

	ctrlEnter := tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModCtrl}
	t.Logf("ctrl+enter String()=%q", ctrlEnter.String())

	m, cmd := m.Update(ctrlEnter)
	var sentMsg tea.Msg
	if cmd != nil {
		sentMsg = cmd()
	}

	if _, ok := sentMsg.(composer.SendMsg); ok {
		t.Fatal("ctrl+enter must NOT send — it should insert a newline")
	}
	m = typeText(t, m, "line2")
	if !strings.Contains(m.Value(), "\n") {
		t.Errorf("expected newline in value after ctrl+enter, got: %q", m.Value())
	}
}

func TestInputModel_Enter_EmptyTextNoSend(t *testing.T) {
	m := composer.NewInputModel()
	m.SetSize(80, 6)

	_, cmdFn := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmdFn != nil {
		msg := cmdFn()
		if _, ok := msg.(composer.SendMsg); ok {
			t.Error("expected no SendMsg for empty input")
		}
	}
}

// TestInputModel_CtrlJ_InsertsNewline verifies that Ctrl+J (the universal fallback)
// inserts a newline. \n (0x0A) is always distinct from Enter (\r, 0x0D) in every terminal.
func TestInputModel_CtrlJ_InsertsNewline(t *testing.T) {
	m := composer.NewInputModel()
	m.SetSize(80, 6)
	m = typeText(t, m, "line1")

	ctrlJ := tea.KeyPressMsg{Code: 'j', Mod: tea.ModCtrl}
	t.Logf("ctrl+j String()=%q", ctrlJ.String())

	m, cmd := m.Update(ctrlJ)
	var sentMsg tea.Msg
	if cmd != nil {
		sentMsg = cmd()
	}

	if _, ok := sentMsg.(composer.SendMsg); ok {
		t.Fatal("ctrl+j must NOT send the message — it should insert a newline")
	}
	m = typeText(t, m, "line2")
	if !strings.Contains(m.Value(), "\n") {
		t.Errorf("expected newline in value after ctrl+j, got: %q", m.Value())
	}
}

// TestInputModel_AltEnter_InsertsNewline verifies that Alt+Enter inserts a newline
// rather than sending the message (cross-terminal fallback for Shift+Enter).
func TestInputModel_AltEnter_InsertsNewline(t *testing.T) {
	m := composer.NewInputModel()
	m.SetSize(80, 6)
	m = typeText(t, m, "line1")

	altEnter := tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModAlt}
	t.Logf("alt+enter String()=%q", altEnter.String())

	m, cmd := m.Update(altEnter)
	var sentMsg tea.Msg
	if cmd != nil {
		sentMsg = cmd()
	}

	if _, ok := sentMsg.(composer.SendMsg); ok {
		t.Fatal("alt+enter must NOT send the message — it should insert a newline")
	}
	m = typeText(t, m, "line2")
	if !strings.Contains(m.Value(), "\n") {
		t.Errorf("expected newline in value after alt+enter, got: %q (alt+enter String=%q)",
			m.Value(), altEnter.String())
	}
}

// TestInputModel_ShiftEnter_InsertsNewline verifies that Shift+Enter inserts a newline
// (works in Kitty-protocol terminals like iTerm2, Ghostty, WezTerm).
func TestInputModel_ShiftEnter_InsertsNewline(t *testing.T) {
	m := composer.NewInputModel()
	m.SetSize(80, 6)
	m = typeText(t, m, "line1")

	shiftEnter := tea.KeyPressMsg{Code: tea.KeyEnter, Mod: tea.ModShift}
	t.Logf("shift+enter String()=%q", shiftEnter.String())

	m, cmd := m.Update(shiftEnter)
	var sentMsg tea.Msg
	if cmd != nil {
		sentMsg = cmd()
	}

	if _, ok := sentMsg.(composer.SendMsg); ok {
		t.Fatal("shift+enter must NOT send the message — it should insert a newline")
	}
	m = typeText(t, m, "line2")
	if !strings.Contains(m.Value(), "\n") {
		t.Errorf("expected newline in value after shift+enter, got: %q", m.Value())
	}
}

func TestInputModel_View_NotEmpty(t *testing.T) {
	m := composer.NewInputModel()
	m.SetSize(80, 6)
	v := m.View(theme.CatppuccinMocha)
	if v == "" {
		t.Error("expected non-empty view")
	}
}

func TestInputModel_View_SpansTerminalWidth(t *testing.T) {
	const w = 80
	m := composer.NewInputModel()
	m.SetSize(w, 6)

	lines := strings.Split(strings.TrimRight(m.View(theme.CatppuccinMocha), "\n"), "\n")
	if len(lines) == 0 {
		t.Fatal("expected non-empty view")
	}
	if got := lipgloss.Width(lines[0]); got != w {
		t.Errorf("expected rendered width %d, got %d", w, got)
	}
}

func TestInputModel_ShellMode_SetsPlaceholder(t *testing.T) {
	m := composer.NewInputModel()
	m.SetSize(80, 6)
	m = typeText(t, m, "!")
	m.SyncShellChrome()

	if !strings.Contains(m.Placeholder(), "enter to run") {
		t.Errorf("expected shell-mode placeholder, got %q", m.Placeholder())
	}
}
