package proj_test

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

func TestAgentModelFor_NilRegistry(t *testing.T) {
	t.Parallel()
	if _, ok := proj.AgentModelFor(nil, agent.Def{Model: "x"}); ok {
		t.Fatal("nil registry should not pick")
	}
}

func TestSelectModel_Noop(t *testing.T) {
	t.Parallel()
	if proj.SelectModel(nil, "a", "b").OK {
		t.Fatal("nil registry is a no-op")
	}
}

func TestGroupFallback_Empty(t *testing.T) {
	t.Parallel()
	if proj.GroupFallback(nil, "g", "m", nil).OK {
		t.Fatal("nil registry")
	}
}

func TestSelectAgent_Unknown(t *testing.T) {
	t.Parallel()
	if proj.SelectAgent(nil, "build", "no-such-agent-xyz").OK {
		t.Fatal("unknown")
	}
}
