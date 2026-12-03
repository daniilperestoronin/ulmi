package agent_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/task"
)

func TestNewTaskTool_AppliesConfigMaxDepth(t *testing.T) {
	rt := agent.NewRuntime(agent.RuntimeConfig{
		Cfg: &config.Config{
			Agents: config.AgentsConfig{MaxDepth: 1},
		},
		Catalog: agent.NewSubagentCatalog(nil),
	})
	tool := agent.NewTaskTool(rt)

	// Probe via depth limit: at depth 1 with max 1, Run should fail.
	ctx := task.WithDepth(t.Context(), 1)
	_, err := tool.Run(ctx, []byte(`{"prompt":"nested"}`))
	if err == nil {
		t.Fatal("expected depth limit error")
	}
	if got := err.Error(); !containsSub(got, "maximum sub-agent nesting depth (1)") {
		t.Errorf("error = %q", got)
	}
}

func TestNewTaskTool_DefaultMaxDepth(t *testing.T) {
	rt := agent.NewRuntime(agent.RuntimeConfig{
		Catalog: agent.NewSubagentCatalog(nil),
	})
	tool := agent.NewTaskTool(rt)
	ctx := task.WithDepth(t.Context(), 3)
	_, err := tool.Run(ctx, []byte(`{"prompt":"nested"}`))
	if err == nil {
		t.Fatal("expected depth limit error at default max 3")
	}
	if got := err.Error(); !containsSub(got, "maximum sub-agent nesting depth (3)") {
		t.Errorf("error = %q", got)
	}
}

func containsSub(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
