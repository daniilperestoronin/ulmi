package ops_test

import (
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

func TestPsModel_View_EmptyStateKeepsFrame(t *testing.T) {
	m := ops.NewPsModel(nil)
	m.SetSize(80, 24)
	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "No shell sessions yet") {
		t.Fatalf("empty view:\n%s", out)
	}
}

func TestPsModel_View_ListShowsSession(t *testing.T) {
	sessions := []ops.ShellItem{{
		ID:        "user-shell-abcdef12-3456-7890-abcd-ef0123456789",
		Shell:     "zsh",
		Command:   "sleep 60",
		Status:    ops.ShellRunning,
		Source:    ops.ShellSourceUser,
		StartedAt: time.Now(),
		Output:    "ready\n",
	}}
	m := ops.NewPsModel(sessions)
	m.SetSize(100, 30)
	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "! zsh · sleep 60") {
		t.Fatalf("missing human title:\n%s", out)
	}
	if !strings.Contains(out, "running") {
		t.Fatalf("missing status:\n%s", out)
	}
	if !strings.Contains(out, "… ready") {
		t.Fatalf("missing output preview:\n%s", out)
	}
	if !strings.Contains(out, "Shell Sessions") {
		t.Fatalf("expected list title:\n%s", out)
	}
	if strings.Contains(out, "user-she") {
		t.Fatalf("list should not show truncated user-shell id:\n%s", out)
	}
}

func TestPsModel_Update_EnterAttach(t *testing.T) {
	m := ops.NewPsModel([]ops.ShellItem{{
		ID:      "id1",
		Shell:   "zsh",
		Command: "echo hi",
		Status:  ops.ShellRunning,
	}})
	m.SetSize(80, 24)
	listOut := m.View(theme.CatppuccinMocha)
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	if cmd != nil {
		t.Fatal("enter should not emit cmd")
	}
	out := m.View(theme.CatppuccinMocha)
	// Same chrome as the chat terminal card.
	if !strings.Contains(out, "❯ zsh") {
		t.Fatalf("expected terminal card header:\n%s", out)
	}
	if !strings.Contains(out, "● running") {
		t.Fatalf("expected running footer:\n%s", out)
	}
	if !strings.Contains(out, "esc: detach") {
		t.Fatalf("expected detach hint:\n%s", out)
	}
	if !strings.Contains(out, "Attach bash zsh · echo hi") {
		t.Fatalf("expected human title, not raw id:\n%s", out)
	}
	if strings.Contains(out, "user-she") {
		t.Fatalf("should not show truncated user-shell id:\n%s", out)
	}
	// Attach uses the same outer picker frame as the list.
	if lipgloss.Width(out) != lipgloss.Width(listOut) {
		t.Fatalf("attach width %d != list width %d", lipgloss.Width(out), lipgloss.Width(listOut))
	}
	if lipgloss.Height(out) != lipgloss.Height(listOut) {
		t.Fatalf("attach height %d != list height %d", lipgloss.Height(out), lipgloss.Height(listOut))
	}
}

func TestPsModel_Update_AttachForwardsKeys(t *testing.T) {
	m := ops.NewPsModel([]ops.ShellItem{{
		ID:      "id1",
		Shell:   "zsh",
		Command: "cat",
		Status:  ops.ShellRunning,
	}})
	m.SetSize(80, 24)
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	m, cmd := m.Update(tea.KeyPressMsg{Text: "a", Code: 'a'})
	if cmd == nil {
		t.Fatal("expected PsInputMsg cmd")
	}
	msg := cmd()
	in, ok := msg.(ops.PsInputMsg)
	if !ok {
		t.Fatalf("got %T", msg)
	}
	if in.ID != "id1" || string(in.Data) != "a" {
		t.Fatalf("PsInputMsg = %+v", in)
	}
	// Local echo appears inside the terminal card body (no separate "> " prompt).
	if !strings.Contains(m.View(theme.CatppuccinMocha), "a█") {
		t.Fatalf("expected local echo in terminal card:\n%s", m.View(theme.CatppuccinMocha))
	}
}

func TestPsModel_Update_AttachLocalEchoBackspace(t *testing.T) {
	m := ops.NewPsModel([]ops.ShellItem{{
		ID:      "id1",
		Shell:   "zsh",
		Command: "cat",
		Status:  ops.ShellRunning,
	}})
	m.SetSize(80, 24)
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	m, _ = m.Update(tea.KeyPressMsg{Text: "a", Code: 'a'})
	m, _ = m.Update(tea.KeyPressMsg{Text: "b", Code: 'b'})
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyBackspace, Text: "backspace"})
	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "a█") {
		t.Fatalf("expected draft after backspace:\n%s", out)
	}
	if strings.Contains(out, "ab█") {
		t.Fatalf("backspace should remove last rune:\n%s", out)
	}
}

func TestPsModel_Update_AttachEnterKeepsLocalEcho(t *testing.T) {
	m := ops.NewPsModel([]ops.ShellItem{{
		ID:      "id1",
		Shell:   "zsh",
		Command: "sleep 30",
		Status:  ops.ShellRunning,
	}})
	m.SetSize(80, 24)
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	m, _ = m.Update(tea.KeyPressMsg{Text: "d", Code: 'd'})
	m, _ = m.Update(tea.KeyPressMsg{Text: "s", Code: 's'})
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	out := m.View(theme.CatppuccinMocha)
	// Enter must not wipe the line while PTY echo is still empty (e.g. sleep).
	if !strings.Contains(out, "ds") {
		t.Fatalf("typed line should stay visible after enter:\n%s", out)
	}
	if !strings.Contains(out, "█") {
		t.Fatalf("expected cursor after committed line:\n%s", out)
	}
}

func TestPsModel_SetSessions_ClearsDraftWhenEchoCaughtUp(t *testing.T) {
	m := ops.NewPsModel([]ops.ShellItem{{
		ID:      "id1",
		Shell:   "zsh",
		Command: "cat",
		Status:  ops.ShellRunning,
	}})
	m.SetSize(80, 24)
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	m, _ = m.Update(tea.KeyPressMsg{Text: "h", Code: 'h'})
	m, _ = m.Update(tea.KeyPressMsg{Text: "i", Code: 'i'})
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	// PTY echoed the same bytes — draft should clear without doubling.
	m.SetSessions([]ops.ShellItem{{
		ID:      "id1",
		Shell:   "zsh",
		Command: "cat",
		Status:  ops.ShellRunning,
		Output:  "hi\n",
	}})
	out := m.View(theme.CatppuccinMocha)
	if strings.Count(out, "hi") != 1 {
		t.Fatalf("expected single echo of hi:\n%s", out)
	}
	if !strings.Contains(out, "█") {
		t.Fatalf("expected cursor:\n%s", out)
	}
}

func TestPsModel_Update_AttachSendsQToPty(t *testing.T) {
	m := ops.NewPsModel([]ops.ShellItem{{
		ID:      "id1",
		Shell:   "zsh",
		Command: "cat",
		Status:  ops.ShellRunning,
	}})
	m.SetSize(80, 24)
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	m, cmd := m.Update(tea.KeyPressMsg{Text: "q", Code: 'q'})
	if cmd == nil {
		t.Fatal("q should go to PTY, not detach")
	}
	in := cmd().(ops.PsInputMsg)
	if string(in.Data) != "q" {
		t.Fatalf("data = %q", in.Data)
	}
	if !strings.Contains(m.View(theme.CatppuccinMocha), "● running") {
		t.Fatal("should stay in attach terminal card")
	}
}

func TestPsModel_Update_EscDetachesNotKill(t *testing.T) {
	m := ops.NewPsModel([]ops.ShellItem{{
		ID:      "id1",
		Command: "sleep 60",
		Status:  ops.ShellRunning,
	}})
	m.SetSize(80, 24)
	m, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter, Text: "enter"})
	m, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape, Text: "esc"})
	if cmd != nil {
		t.Fatal("esc from attach should not kill")
	}
	if !strings.Contains(m.View(theme.CatppuccinMocha), "Shell Sessions") {
		t.Fatalf("expected list after detach:\n%s", m.View(theme.CatppuccinMocha))
	}
}

func TestPsModel_Update_KillFromList(t *testing.T) {
	m := ops.NewPsModel([]ops.ShellItem{{
		ID:      "killme",
		Command: "sleep 60",
		Status:  ops.ShellRunning,
	}})
	m.SetSize(80, 24)
	_, cmd := m.Update(tea.KeyPressMsg{Text: "x", Code: 'x'})
	if cmd == nil {
		t.Fatal("expected kill cmd")
	}
	msg := cmd()
	kill, ok := msg.(ops.PsKillMsg)
	if !ok || kill.ID != "killme" {
		t.Fatalf("got %#v", msg)
	}
}

func TestPsModel_Update_Closed(t *testing.T) {
	m := ops.NewPsModel(nil)
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEscape, Text: "esc"})
	if cmd == nil {
		t.Fatal("expected close")
	}
	if _, ok := cmd().(ops.PsClosedMsg); !ok {
		t.Fatal("want PsClosedMsg")
	}
}

func TestRenderTerminalCard_MatchesChatChrome(t *testing.T) {
	got := strip.RenderTerminalCard(theme.CatppuccinMocha, strip.TerminalCard{
		Shell:     "zsh",
		Command:   "sleep 120",
		Body:      "ds",
		Running:   true,
		Width:     80,
		ScrollPct: -1,
	})
	if !strings.Contains(got, "❯ zsh") {
		t.Fatalf("missing shell header:\n%s", got)
	}
	if !strings.Contains(got, "sleep 120") {
		t.Fatalf("missing command:\n%s", got)
	}
	if !strings.Contains(got, "ds") {
		t.Fatalf("missing body:\n%s", got)
	}
	if !strings.Contains(got, "● running") {
		t.Fatalf("missing running footer:\n%s", got)
	}
}
