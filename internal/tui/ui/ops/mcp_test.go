package ops_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

func TestMCPModel_View_EmptyState(t *testing.T) {
	m := ops.NewMCPModel(nil)
	m.SetSize(80, 24)

	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "No MCP servers") {
		t.Errorf("expected 'No MCP servers' in view, got %q", out)
	}
}

func TestMCPModel_View_ShowsServers(t *testing.T) {
	states := []ops.MCPServerItem{
		{Name: "server-a", Status: ops.MCPConnected, Tools: []ops.MCPToolItem{{Name: "tool1"}}},
		{Name: "server-b", Status: ops.MCPError},
	}
	m := ops.NewMCPModel(states)
	m.SetSize(120, 40)

	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "server-a") {
		t.Errorf("expected 'server-a' in view, got %q", out)
	}
	if !strings.Contains(out, "server-b") {
		t.Errorf("expected 'server-b' in view, got %q", out)
	}
}

func TestMCPModel_NavigateDown(t *testing.T) {
	states := []ops.MCPServerItem{
		{Name: "srv1", Status: ops.MCPConnected},
		{Name: "srv2", Status: ops.MCPDisabled},
	}
	m := ops.NewMCPModel(states)
	m.SetSize(80, 24)

	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "j"})
	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "srv2") {
		t.Errorf("expected cursor on srv2 after down, got %q", out)
	}
}

func TestMCPModel_EnterDetail(t *testing.T) {
	states := []ops.MCPServerItem{
		{Name: "my-server", Status: ops.MCPConnected, Tools: []ops.MCPToolItem{
			{Name: "read_file", Description: "Read a file"},
			{Name: "write_file", Description: "Write a file"},
		}},
	}
	m := ops.NewMCPModel(states)
	m.SetSize(120, 40)

	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "enter"})
	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "read_file") {
		t.Errorf("expected 'read_file' in detail view, got %q", out)
	}
	if !strings.Contains(out, "write_file") {
		t.Errorf("expected 'write_file' in detail view, got %q", out)
	}
}

func TestMCPModel_Close(t *testing.T) {
	states := []ops.MCPServerItem{
		{Name: "srv", Status: ops.MCPConnected},
	}
	m := ops.NewMCPModel(states)
	m.SetSize(80, 24)

	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "q"})
	if cmd == nil {
		t.Fatal("expected close command")
	}
	msg := cmd()
	if _, ok := msg.(ops.MCPClosedMsg); !ok {
		t.Errorf("expected MCPClosedMsg, got %T", msg)
	}
}

func TestMCPModel_Reconnect(t *testing.T) {
	states := []ops.MCPServerItem{
		{Name: "target", Status: ops.MCPError},
	}
	m := ops.NewMCPModel(states)
	m.SetSize(80, 24)

	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "r"})
	if cmd == nil {
		t.Fatal("expected reconnect command")
	}
	msg := cmd()
	rmsg, ok := msg.(ops.MCPReconnectMsg)
	if !ok {
		t.Fatalf("expected MCPReconnectMsg, got %T", msg)
	}
	if rmsg.Server != "target" {
		t.Errorf("server = %q, want %q", rmsg.Server, "target")
	}
}

func TestMCPModel_DisableToggle(t *testing.T) {
	states := []ops.MCPServerItem{
		{Name: "srv", Status: ops.MCPConnected},
	}
	m := ops.NewMCPModel(states)
	m.SetSize(80, 24)

	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "d"})
	if cmd == nil {
		t.Fatal("expected disable command")
	}
	msg := cmd()
	if dmsg, ok := msg.(ops.MCPDisableMsg); !ok {
		t.Fatalf("expected MCPDisableMsg, got %T", msg)
	} else if dmsg.Server != "srv" {
		t.Errorf("server = %q, want %q", dmsg.Server, "srv")
	}
}

func TestMCPModel_EnableToggle(t *testing.T) {
	states := []ops.MCPServerItem{
		{Name: "srv", Status: ops.MCPDisabled},
	}
	m := ops.NewMCPModel(states)
	m.SetSize(80, 24)

	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "d"})
	if cmd == nil {
		t.Fatal("expected enable command")
	}
	msg := cmd()
	if emsg, ok := msg.(ops.MCPEnableMsg); !ok {
		t.Fatalf("expected MCPEnableMsg, got %T", msg)
	} else if emsg.Server != "srv" {
		t.Errorf("server = %q, want %q", emsg.Server, "srv")
	}
}

func TestMCPModel_ToolToggle(t *testing.T) {
	states := []ops.MCPServerItem{
		{Name: "srv", Status: ops.MCPConnected, Tools: []ops.MCPToolItem{
			{Name: "my-tool", Description: "Does stuff"},
		}},
	}
	m := ops.NewMCPModel(states)
	m.SetSize(120, 40)

	// Enter detail mode.
	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "enter"})
	// Toggle the tool using "t" key.
	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "t"})
	if cmd == nil {
		t.Fatal("expected tool toggle command")
	}
	msg := cmd()
	tmsg, ok := msg.(ops.MCPToolToggleMsg)
	if !ok {
		t.Fatalf("expected MCPToolToggleMsg, got %T", msg)
	}
	if tmsg.Server != "srv" || tmsg.Tool != "my-tool" {
		t.Errorf("toggle msg: server=%q tool=%q, want srv/my-tool", tmsg.Server, tmsg.Tool)
	}
}

func TestMCPModel_ToolToggle_SpaceKey(t *testing.T) {
	states := []ops.MCPServerItem{
		{Name: "srv", Status: ops.MCPConnected, Tools: []ops.MCPToolItem{
			{Name: "my-tool", Description: "Does stuff"},
		}},
	}
	m := ops.NewMCPModel(states)
	m.SetSize(120, 40)

	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "enter"})
	// Toggle using space key (Bubble Tea v2 reports it as "space" text).
	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "space"})
	if cmd == nil {
		t.Fatal("expected tool toggle command from space key")
	}
	msg := cmd()
	if _, ok := msg.(ops.MCPToolToggleMsg); !ok {
		t.Fatalf("expected MCPToolToggleMsg, got %T", msg)
	}
}

func TestMCPModel_DetailBackNavigation(t *testing.T) {
	states := []ops.MCPServerItem{
		{Name: "srv", Status: ops.MCPConnected, Tools: []ops.MCPToolItem{{Name: "t"}}},
	}
	m := ops.NewMCPModel(states)
	m.SetSize(120, 40)

	// Enter detail mode.
	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "enter"})
	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "Tools") {
		t.Error("expected detail view")
	}

	// Press Esc to go back.
	m, _ = m.Update(tea.KeyPressMsg{Code: -1, Text: "esc"})
	out = m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "MCP Servers") {
		t.Error("expected list view after Esc")
	}
}
