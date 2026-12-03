package list_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/slash"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func TestHelpModel_View_UsesPickerFrame(t *testing.T) {
	m := list.NewHelpModel(list.DefaultHelpEntries("Ctrl+X"))
	m.SetSize(80, 24)

	view := m.View(theme.CatppuccinMocha)
	if !strings.Contains(view, "Help") {
		t.Fatalf("expected Help title, got:\n%s", view)
	}
	if !strings.Contains(view, "Keybindings") {
		t.Fatalf("expected Keybindings section, got:\n%s", view)
	}
	lines := strings.Split(view, "\n")
	// Shared picker frame: max(20, termH-4) → 20 for height 24.
	if len(lines) > 24 {
		t.Fatalf("help view taller than terminal: %d lines", len(lines))
	}
}

func TestHelpModel_Update_PagesLeftRight(t *testing.T) {
	m := list.NewHelpModel(list.DefaultHelpEntries("Ctrl+X"))
	cmds := make([]slash.Command, 40)
	for i := range cmds {
		cmds[i] = slash.Command{Name: "cmd", Description: "d"}
	}
	m.SetCommands(cmds)
	m.SetSize(80, 20)

	page1 := m.View(theme.CatppuccinMocha)
	if !strings.Contains(page1, "page ") {
		t.Fatalf("expected page indicator on small terminal, got:\n%s", page1)
	}

	m, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "right"})
	if cmd != nil {
		t.Fatal("paging should not emit a command")
	}
	page2 := m.View(theme.CatppuccinMocha)
	if page1 == page2 {
		t.Fatal("right should advance to the next help page")
	}
	if !strings.Contains(page2, "page 2") {
		t.Fatalf("expected page 2 after right, got:\n%s", page2)
	}

	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "left"})
	back := m.View(theme.CatppuccinMocha)
	if !strings.Contains(back, "page 1") {
		t.Fatalf("expected page 1 after left, got:\n%s", back)
	}
}

func TestHelpModel_Update_Close(t *testing.T) {
	m := list.NewHelpModel(list.DefaultHelpEntries("Ctrl+X"))
	m.SetSize(80, 24)

	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "q"})
	if cmd == nil {
		t.Fatal("q should close help")
	}
	if _, ok := cmd().(list.HelpClosedMsg); !ok {
		t.Fatal("expected HelpClosedMsg")
	}
}

func TestHelpModel_View_NoSelectionCursor(t *testing.T) {
	m := list.NewHelpModel(list.DefaultHelpEntries("Ctrl+X"))
	m.SetSize(80, 24)

	view := m.View(theme.CatppuccinMocha)
	if strings.Contains(view, "▶") {
		t.Fatalf("help should not show a selection cursor, got:\n%s", view)
	}
}

func TestHelpModel_View_UsesSetCommands(t *testing.T) {
	m := list.NewHelpModel(nil)
	m.SetCommands([]slash.Command{{
		Name:        "zzhelp",
		Description: "injected only",
		Custom:      true,
	}})
	m.SetSize(80, 24)
	view := m.View(theme.CatppuccinMocha)
	if !strings.Contains(view, "/zzhelp [custom]") {
		t.Fatalf("help must render SetCommands entries, got:\n%s", view)
	}
	if !strings.Contains(view, "injected only") {
		t.Fatalf("help must render command description, got:\n%s", view)
	}
}

func TestHelpModel_View_DoesNotCallPackageAll(t *testing.T) {
	m := list.NewHelpModel(list.DefaultHelpEntries("Ctrl+X"))
	m.SetSize(80, 40)
	view := m.View(theme.CatppuccinMocha)
	if strings.Contains(view, "/compact") {
		t.Fatal("help must not list process-global slash commands without SetCommands")
	}
}
