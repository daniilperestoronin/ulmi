package ops_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

func TestPermissionsModel_CycleToolLevel(t *testing.T) {
	m := ops.NewPermissionsModel(config.PermissionsConfig{
		Edit: "ask",
		Bash: "ask",
		Tools: map[string]string{
			"read": "allow",
			"bash": "ask",
		},
	}, "manual", []string{"read", "bash"})

	// Move to the first tool row (after preset, edit, bash).
	for i := 0; i < 3; i++ {
		var cmd tea.Cmd
		m, cmd = m.Update(tea.KeyPressMsg{Code: -1, Text: "down"})
		_ = cmd
	}

	var cmd tea.Cmd
	_, cmd = m.Update(tea.KeyPressMsg{Code: -1, Text: "right"})
	if cmd == nil {
		t.Fatal("expected PermissionsChangedMsg cmd after cycle")
	}
	msg := cmd()
	changed, ok := msg.(ops.PermissionsChangedMsg)
	if !ok {
		t.Fatalf("got %T, want PermissionsChangedMsg", msg)
	}
	// cycleLevel order: ask → allow → deny. From allow, right → deny.
	if got := changed.Config.Tools["read"]; got != "deny" {
		t.Errorf("tools.read after cycle: want deny, got %q", got)
	}
}

func TestPermissionsModel_View_ListsTools(t *testing.T) {
	m := ops.NewPermissionsModel(config.PermissionsConfig{
		Tools: map[string]string{"read": "allow", "bash": "ask"},
	}, "manual", []string{"read", "bash"})
	m.SetSize(80, 40)
	view := m.View(theme.CatppuccinMocha)
	for _, want := range []string{"Permissions", "read", "bash", "edit (category)", "── tools ──"} {
		if !strings.Contains(view, want) {
			t.Errorf("View missing %q\n%s", want, view)
		}
	}
}

func TestPermissionsModel_CyclePreset(t *testing.T) {
	m := ops.NewPermissionsModel(config.PermissionsConfig{}, "manual", nil)
	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "right"})
	if cmd == nil {
		t.Fatal("expected PermissionsChangedMsg")
	}
	msg := cmd()
	changed, ok := msg.(ops.PermissionsChangedMsg)
	if !ok {
		t.Fatalf("got %T", msg)
	}
	if changed.Preset != "accept_edits" {
		t.Fatalf("preset = %q", changed.Preset)
	}
}

func TestPermissionsModel_EmptyPresetParsesConfig(t *testing.T) {
	m := ops.NewPermissionsModel(config.PermissionsConfig{Preset: "dont-ask"}, "", nil)
	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "right"})
	if cmd == nil {
		t.Fatal("expected PermissionsChangedMsg")
	}
	msg := cmd()
	changed, ok := msg.(ops.PermissionsChangedMsg)
	if !ok {
		t.Fatalf("got %T", msg)
	}
	if changed.Preset != "manual" {
		t.Fatalf("dont_ask + right should wrap to manual, got %q", changed.Preset)
	}
}
