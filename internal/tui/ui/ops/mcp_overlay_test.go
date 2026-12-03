package ops_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

func TestMCPModel_View_EmptyStateKeepsFrame(t *testing.T) {
	m := ops.NewMCPModel(nil)
	m.SetSize(100, 30)
	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(ansi.Strip(out), "No MCP servers configured") {
		t.Fatalf("expected empty MCP message, got:\n%s", out)
	}
	assertPickerBorderIntact(t, out)
}

func TestMCPModel_View_ListTruncatesLongNames(t *testing.T) {
	states := []ops.MCPServerItem{{
		Name:   strings.Repeat("very-long-server-name-", 8),
		Status: ops.MCPConnected,
		Tools:  []ops.MCPToolItem{{Name: "t", Description: "d"}},
	}}
	m := ops.NewMCPModel(states)
	m.SetSize(80, 24)
	out := m.View(theme.CatppuccinMocha)
	assertPickerBorderIntact(t, out)
}

func assertPickerBorderIntact(t *testing.T, out string) {
	t.Helper()
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) < 3 {
		t.Fatalf("overlay too short (%d lines)", len(lines))
	}

	wantW := lipgloss.Width(lines[0])
	for i, line := range lines {
		gotW := lipgloss.Width(line)
		if gotW != wantW {
			t.Errorf("line %d width %d != frame width %d: %q", i, gotW, wantW, ansi.Strip(line))
		}
	}

	top := ansi.Strip(lines[0])
	if !strings.ContainsAny(top, "╮┐") {
		t.Errorf("missing top-right corner: %q", top)
	}
	bottom := ansi.Strip(lines[len(lines)-1])
	if !strings.ContainsAny(bottom, "╯┘") {
		t.Errorf("missing bottom-right corner: %q", bottom)
	}
}
