package tui

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/customcmd"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestApplyCustomCommandOverrides_RestoresAllowedTools(t *testing.T) {
	reg := tool.NewRegistry()
	app := New(ctxTestProvider{}, "ollama/qwen3", nil,
		WithTools(reg),
		WithAgent(agent.BuildDef), // AllowedTools == nil → all tools
	)

	app = applyCustomCommandOverrides(app, customcmd.Command{
		AllowedTools: []string{"read", "bash"},
	})
	if !app.turn.CustomAllowedToolsRestoreOn {
		t.Fatal("expected restore flag set")
	}
	if len(app.deps.agentDef.AllowedTools) != 2 {
		t.Fatalf("allowed tools = %v", app.deps.agentDef.AllowedTools)
	}

	app = restoreCustomAllowedTools(app)
	if app.turn.CustomAllowedToolsRestoreOn {
		t.Fatal("restore flag should clear")
	}
	if app.deps.agentDef.AllowedTools != nil {
		t.Fatalf("expected nil AllowedTools after restore, got %v", app.deps.agentDef.AllowedTools)
	}
}
