package tui

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
)

func TestAgentItemFrom_CopiesPickerFields(t *testing.T) {
	t.Parallel()
	got := proj.AgentItemFrom(agent.Def{
		Name:         "explore",
		Description:  "read-only scout",
		Mode:         agent.ModeAsk,
		AllowedTools: []string{"read", "grep"},
		SystemPrompt: "secret",
		Model:        "mock/model",
	})
	if got.Name != "explore" || got.Description != "read-only scout" {
		t.Fatalf("labels = %+v", got)
	}
	if got.Mode != string(agent.ModeAsk) {
		t.Fatalf("mode = %q", got.Mode)
	}
	if len(got.AllowedTools) != 2 || got.AllowedTools[0] != "read" {
		t.Fatalf("tools = %+v", got.AllowedTools)
	}
}

func TestAgentItemsFrom_Empty(t *testing.T) {
	t.Parallel()
	if proj.AgentItemsFrom(nil) != nil {
		t.Fatal("nil defs must map to nil")
	}
}
