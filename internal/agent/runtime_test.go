package agent_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/task"
)

func TestTaskPolicy_WildcardPrefix(t *testing.T) {
	p := agent.NewTaskPolicy(config.TaskPermissionsConfig{
		Rules: []config.TaskPermissionRule{
			{Pattern: "impl*", Allow: true},
			{Pattern: "*", Allow: false},
		},
	})
	if !p.Allow("implementer") {
		t.Fatal("implementer should match impl*")
	}
	if p.Allow("explore") {
		t.Fatal("explore should be denied by *")
	}
}

func TestRuntime_NamedAgentInTaskTool(t *testing.T) {
	subProvider := &mockProvider{turns: []providerTurn{
		{content: "explored"},
	}}

	rt := agent.NewRuntime(agent.RuntimeConfig{
		Provider:      subProvider,
		Model:         "mock/explore",
		AllTools:      tool.NewRegistry(),
		Catalog:       agent.NewSubagentCatalog(nil),
		DefaultPrompt: "parent prompt",
	})

	exec := task.RuntimeExecutor{
		RunFunc: func(ctx context.Context, depth int, req task.Request) (string, error) {
			return rt.Run(ctx, agent.TaskRequest{
				Prompt: req.Prompt,
				Agent:  req.Agent,
				Depth:  depth,
			})
		},
	}
	taskTool := task.New(exec)

	raw, _ := json.Marshal(map[string]string{
		"prompt": "scan codebase",
		"agent":  "explore",
	})
	got, err := taskTool.Run(context.Background(), raw)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got != "explored" {
		t.Errorf("got %q, want explored", got)
	}
}

func TestTaskTool_NewParamsUnmarshal(t *testing.T) {
	var captured task.Request
	exec := task.RuntimeExecutor{
		RunFunc: func(_ context.Context, _ int, req task.Request) (string, error) {
			captured = req
			return "ok", nil
		},
	}
	taskTool := task.New(exec)

	raw, _ := json.Marshal(map[string]any{
		"prompt":      "do work",
		"agent":       "implementer",
		"model":       "openai/gpt-4.1-mini",
		"background":  true,
		"worktree":    true,
		"grade":       true,
		"description": "impl task",
		"context": map[string]any{
			"files": []string{"a.go"},
		},
	})
	if _, err := taskTool.Run(context.Background(), raw); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if captured.Agent != "implementer" {
		t.Errorf("agent = %q", captured.Agent)
	}
	if captured.Model != "openai/gpt-4.1-mini" {
		t.Errorf("model = %q", captured.Model)
	}
	if !captured.Background || !captured.Worktree || !captured.Grade {
		t.Errorf("flags bg=%v wt=%v grade=%v", captured.Background, captured.Worktree, captured.Grade)
	}
	if len(captured.Context.Files) != 1 || captured.Context.Files[0] != "a.go" {
		t.Errorf("context files = %v", captured.Context.Files)
	}
}

func TestRuntime_GruntAgentsUseCheapModel(t *testing.T) {
	for _, name := range []string{"explore", "verifier", "bash-runner", "lsp-explore"} {
		t.Run(name, func(t *testing.T) {
			prov := &captureProvider{mockProvider: mockProvider{turns: []providerTurn{{content: "ok"}}}}
			rt := cheapModelRuntime(prov)
			if _, err := rt.Run(context.Background(), agent.TaskRequest{
				Prompt: "scan",
				Agent:  name,
			}); err != nil {
				t.Fatalf("Run: %v", err)
			}
			if prov.last == nil {
				t.Fatal("provider received no request")
			}
			if prov.last.Model != "openai/gpt-4.1-mini" {
				t.Errorf("model = %q, want cheap model", prov.last.Model)
			}
		})
	}
}

func TestRuntime_ImplementerKeepsParentModel(t *testing.T) {
	prov := &captureProvider{mockProvider: mockProvider{turns: []providerTurn{{content: "done"}}}}
	rt := cheapModelRuntime(prov)
	if _, err := rt.Run(context.Background(), agent.TaskRequest{
		Prompt: "implement",
		Agent:  "implementer",
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if prov.last == nil || prov.last.Model != "anthropic/claude-sonnet-4-5" {
		t.Fatalf("implementer model = %v", prov.last)
	}
}

func TestRuntime_NamedAgentModelOverridesCheapModel(t *testing.T) {
	prov := &captureProvider{mockProvider: mockProvider{turns: []providerTurn{{content: "ok"}}}}
	rt := agent.NewRuntime(agent.RuntimeConfig{
		Provider: prov,
		Model:    "anthropic/claude-sonnet-4-5",
		AllTools: tool.NewRegistry(),
		Catalog:  agent.NewSubagentCatalog(nil),
		Cfg: &config.Config{
			Agents: config.AgentsConfig{
				CheapModel: "openai/gpt-4.1-mini",
				Named: map[string]config.AgentConfig{
					"explore": {Model: "ollama/qwen3-coder"},
				},
			},
		},
	})
	if _, err := rt.Run(context.Background(), agent.TaskRequest{
		Prompt: "scan",
		Agent:  "explore",
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if prov.last == nil || prov.last.Model != "ollama/qwen3-coder" {
		t.Fatalf("named override model = %v", prov.last)
	}
}

func TestRuntime_RequestModelOverridesCheapModel(t *testing.T) {
	prov := &captureProvider{mockProvider: mockProvider{turns: []providerTurn{{content: "ok"}}}}
	rt := cheapModelRuntime(prov)
	if _, err := rt.Run(context.Background(), agent.TaskRequest{
		Prompt: "scan",
		Agent:  "explore",
		Model:  "gemini/gemini-2.5-flash",
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if prov.last == nil || prov.last.Model != "gemini/gemini-2.5-flash" {
		t.Fatalf("request model = %v", prov.last)
	}
}

func TestRuntime_EmptyCheapModelKeepsParent(t *testing.T) {
	prov := &captureProvider{mockProvider: mockProvider{turns: []providerTurn{{content: "ok"}}}}
	rt := agent.NewRuntime(agent.RuntimeConfig{
		Provider: prov,
		Model:    "anthropic/claude-sonnet-4-5",
		AllTools: tool.NewRegistry(),
		Catalog:  agent.NewSubagentCatalog(nil),
		Cfg:      &config.Config{},
	})
	if _, err := rt.Run(context.Background(), agent.TaskRequest{
		Prompt: "scan",
		Agent:  "explore",
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if prov.last == nil || prov.last.Model != "anthropic/claude-sonnet-4-5" {
		t.Fatalf("fallback model = %v", prov.last)
	}
}

func cheapModelRuntime(prov llm.Provider) *agent.Runtime {
	return agent.NewRuntime(agent.RuntimeConfig{
		Provider: prov,
		Model:    "anthropic/claude-sonnet-4-5",
		AllTools: tool.NewRegistry(),
		Catalog:  agent.NewSubagentCatalog(nil),
		Cfg: &config.Config{
			Agents: config.AgentsConfig{CheapModel: "openai/gpt-4.1-mini"},
		},
	})
}

// Ensure mockProvider from engine_test.go satisfies llm.Provider.
var _ llm.Provider = (*mockProvider)(nil)
