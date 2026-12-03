package list_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func TestNewThemePickerModel_CancelRestoresCurrent(t *testing.T) {
	orig := theme.Active()
	theme.Set(theme.Nord)
	t.Cleanup(func() { theme.Set(orig) })

	m := list.NewThemePickerModel(theme.All(), "dracula")
	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "esc"})
	if cmd == nil {
		t.Fatal("esc must emit ThemePickerClosedMsg")
	}
	msg := cmd()
	closed, ok := msg.(list.ThemePickerClosedMsg)
	if !ok {
		t.Fatalf("msg type %T", msg)
	}
	if closed.OriginalName != "dracula" {
		t.Fatalf("OriginalName = %q; want dracula (not process Active %q)", closed.OriginalName, theme.Active().Name)
	}
}
