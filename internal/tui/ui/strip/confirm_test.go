package strip_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

func newConfirm() strip.ConfirmModel {
	return strip.NewConfirmModel("bash", "echo hello", 0, 80)
}

func newConfirmWithAlways() strip.ConfirmModel {
	return strip.NewConfirmModel("bash", "sleep 15", 0, 80).
		WithAllowPattern("sleep *", true)
}

func charMsg(c rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: c, Text: string(c)}
}

func specialMsg(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

func requireMsg[T any](t *testing.T, cmd tea.Cmd) T {
	t.Helper()
	if cmd == nil {
		var zero T
		t.Fatalf("expected command, got nil")
		return zero
	}
	msg := cmd()
	v, ok := msg.(T)
	if !ok {
		var zero T
		t.Fatalf("expected %T, got %T", zero, msg)
		return zero
	}
	return v
}

func TestConfirmModel_Update_YApprovesOnce(t *testing.T) {
	m := newConfirm()
	_, cmd := m.Update(charMsg('y'))
	msg := requireMsg[strip.ConfirmApprovedMsg](t, cmd)
	if msg.Decision != strip.ConfirmOnce {
		t.Fatalf("decision = %v, want Once", msg.Decision)
	}
}

func TestConfirmModel_Update_ASession(t *testing.T) {
	m := newConfirmWithAlways()
	_, cmd := m.Update(charMsg('a'))
	msg := requireMsg[strip.ConfirmApprovedMsg](t, cmd)
	if msg.Decision != strip.ConfirmSession {
		t.Fatalf("decision = %v, want Session", msg.Decision)
	}
}

func TestConfirmModel_Update_ShiftAPersist(t *testing.T) {
	m := newConfirmWithAlways()
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'A', Text: "A", Mod: tea.ModShift})
	// Also accept plain "A" string path used by some terminals.
	if cmd == nil {
		_, cmd = m.Update(charMsg('A'))
	}
	msg := requireMsg[strip.ConfirmApprovedMsg](t, cmd)
	if msg.Decision != strip.ConfirmPersist {
		t.Fatalf("decision = %v, want Persist", msg.Decision)
	}
}

func TestConfirmModel_Update_AWithoutPatternIgnored(t *testing.T) {
	m := newConfirm()
	_, cmd := m.Update(charMsg('a'))
	if cmd != nil {
		t.Fatal("expected nil cmd when pattern is empty")
	}
}

func TestConfirmModel_Update_NDenies(t *testing.T) {
	m := newConfirm()
	_, cmd := m.Update(charMsg('n'))
	requireMsg[strip.ConfirmDeniedMsg](t, cmd)
}

func TestConfirmModel_Update_EscDenies(t *testing.T) {
	m := newConfirm()
	_, cmd := m.Update(specialMsg(tea.KeyEscape))
	requireMsg[strip.ConfirmDeniedMsg](t, cmd)
}

func TestConfirmModel_Update_EnterDefaultApproves(t *testing.T) {
	m := newConfirm()
	_, cmd := m.Update(specialMsg(tea.KeyEnter))
	msg := requireMsg[strip.ConfirmApprovedMsg](t, cmd)
	if msg.Decision != strip.ConfirmOnce {
		t.Fatalf("decision = %v, want Once", msg.Decision)
	}
}

func TestConfirmModel_Update_ArrowThenEnterDenies(t *testing.T) {
	m := newConfirm() // Allow + Deny only
	m, _ = m.Update(specialMsg(tea.KeyRight))
	_, cmd := m.Update(specialMsg(tea.KeyEnter))
	requireMsg[strip.ConfirmDeniedMsg](t, cmd)
}

func TestConfirmModel_Update_ArrowToggleBackApproves(t *testing.T) {
	m := newConfirm()
	m, _ = m.Update(specialMsg(tea.KeyRight))
	m, _ = m.Update(specialMsg(tea.KeyLeft))
	_, cmd := m.Update(specialMsg(tea.KeyEnter))
	requireMsg[strip.ConfirmApprovedMsg](t, cmd)
}

func TestConfirmModel_Update_TabCyclesToDenyWithoutPattern(t *testing.T) {
	m := newConfirm()
	m, _ = m.Update(specialMsg(tea.KeyTab))
	_, cmd := m.Update(specialMsg(tea.KeyEnter))
	requireMsg[strip.ConfirmDeniedMsg](t, cmd)
}

func TestConfirmModel_Update_TabCyclesThroughAlways(t *testing.T) {
	m := newConfirmWithAlways()
	m, _ = m.Update(specialMsg(tea.KeyTab)) // session
	_, cmd := m.Update(specialMsg(tea.KeyEnter))
	msg := requireMsg[strip.ConfirmApprovedMsg](t, cmd)
	if msg.Decision != strip.ConfirmSession {
		t.Fatalf("decision = %v, want Session", msg.Decision)
	}
}

func TestConfirmModel_Update_ArrowReturnsNilCmd(t *testing.T) {
	m := newConfirm()
	_, cmd := m.Update(specialMsg(tea.KeyRight))
	if cmd != nil {
		t.Errorf("arrow key should return nil cmd, got non-nil")
	}
}

func TestConfirmModel_Update_NonKeyMsgIgnored(t *testing.T) {
	m := newConfirm()
	_, cmd := m.Update("not a key")
	if cmd != nil {
		t.Errorf("non-key message should produce nil cmd")
	}
}

func TestConfirmModel_View_UsesPassedTheme(t *testing.T) {
	orig := theme.Active()
	theme.Set(theme.Nord)
	t.Cleanup(func() { theme.Set(orig) })

	m := strip.NewConfirmModel("bash", "echo hello", 0, 80)
	dracula := m.View(theme.Dracula)
	nordView := m.View(theme.Nord)
	if dracula == nordView {
		t.Fatal("View must use the passed palette, not theme.Active()")
	}
	if theme.Active().Name != "nord" {
		t.Fatalf("View must not mutate Active: got %q", theme.Active().Name)
	}
}

func TestConfirmModel_View_ContainsToolName(t *testing.T) {
	m := strip.NewConfirmModel("bash", "echo hello", 0, 80)
	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "bash") {
		t.Errorf("view should contain tool name, got %q", v)
	}
}

func TestConfirmModel_View_ContainsSubject(t *testing.T) {
	m := strip.NewConfirmModel("bash", "echo hello", 0, 80)
	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "echo hello") {
		t.Errorf("view should contain subject, got %q", v)
	}
}

func TestConfirmModel_View_ContainsMultilinePaths(t *testing.T) {
	subject := "- 1.py\n- app/2.py"
	m := strip.NewConfirmModel("read", subject, 0, 80)
	v := m.View(theme.CatppuccinMocha)
	for _, want := range []string{"- 1.py", "- app/2.py"} {
		if !strings.Contains(v, want) {
			t.Errorf("view should contain %q, got %q", want, v)
		}
	}
}

func TestConfirmModel_View_ShowsQueueCount(t *testing.T) {
	m := strip.NewConfirmModel("bash", "ls", 3, 80)
	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "3 more") {
		t.Errorf("view should show queue count, got %q", v)
	}
}

func TestConfirmModel_View_ShowsRememberPattern(t *testing.T) {
	m := newConfirmWithAlways()
	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "Will remember: sleep *") {
		t.Errorf("view should show remember hint, got %q", v)
	}
	if !strings.Contains(v, "Always session") || !strings.Contains(v, "Always global") {
		t.Errorf("view should show always buttons, got %q", v)
	}
}

func TestConfirmModel_View_HidesGlobalWhenNotPersistOK(t *testing.T) {
	m := strip.NewConfirmModel("bash", "rm -rf x", 0, 80).
		WithAllowPattern("rm *", false)
	v := m.View(theme.CatppuccinMocha)
	if strings.Contains(v, "Always global") {
		t.Errorf("Always global should be hidden, got %q", v)
	}
	if !strings.Contains(v, "Always session") {
		t.Errorf("Always session should still show, got %q", v)
	}
}

func TestConfirmModel_View_FocusedAllowByDefault(t *testing.T) {
	m := newConfirm()
	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "▸ Allow") {
		t.Errorf("Allow should be focused by default, got %q", v)
	}
}

func TestConfirmModel_View_FocusMovesDeny(t *testing.T) {
	m := newConfirm()
	m, _ = m.Update(specialMsg(tea.KeyRight))
	v := m.View(theme.CatppuccinMocha)
	if !strings.Contains(v, "▸ Deny") {
		t.Errorf("Deny should be focused after right arrow, got %q", v)
	}
}
