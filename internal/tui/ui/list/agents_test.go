package list_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func sampleAgents() []list.AgentItem {
	return []list.AgentItem{
		{Name: "build", Mode: "build", Description: "implement"},
		{Name: "plan", Mode: "plan", Description: "design"},
		{Name: "ask", Mode: "ask", Description: "read-only"},
	}
}

func TestNewAgentsModel_PreselectsCurrent(t *testing.T) {
	m := list.NewAgentsModel(sampleAgents(), "ask")
	m.SetSize(80, 40)

	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "ask") {
		t.Fatalf("picker missing ask profile:\n%s", out)
	}
	if !strings.Contains(out, "(active)") {
		t.Fatalf("expected active marker for current mode:\n%s", out)
	}
}

func TestNewAgentsModel_IncludesAskBuildPlan(t *testing.T) {
	m := list.NewAgentsModel(sampleAgents(), "build")
	m.SetSize(80, 40)
	out := m.View(theme.CatppuccinMocha)
	for _, name := range []string{"build", "plan", "ask"} {
		if !strings.Contains(out, name) {
			t.Errorf("picker missing %q:\n%s", name, out)
		}
	}
}
