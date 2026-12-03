package tui

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestApp_New_AppliesOptions(t *testing.T) {
	var order []string
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil,
		func(a *App) {
			order = append(order, "first")
			a.status.Dir = "/tmp/opt"
		},
		func(a *App) {
			order = append(order, "second")
			a.status.Dir += "/two"
		},
	)
	if got := strings.Join(order, ","); got != "first,second" {
		t.Fatalf("option order = %q, want first,second", got)
	}
	if app.status.Dir != "/tmp/opt/two" {
		t.Fatalf("status.Dir = %q, want /tmp/opt/two", app.status.Dir)
	}
}

func TestApp_New_NilOptionSkipped(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, nil)
	if app.deps == nil || app.overlay == nil {
		t.Fatal("nil Option must not skip construction")
	}
}

func TestApp_New_WithToolsAndAgentOptions(t *testing.T) {
	reg := tool.NewRegistry()
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil,
		WithTools(reg),
		WithAgent(agent.PlanDef),
		WithDir("/tmp/ws"),
	)
	if app.deps.allTools != reg {
		t.Fatal("WithTools Option must write allTools")
	}
	if app.deps.agentDef.Name != agent.PlanDef.Name {
		t.Fatalf("agentDef = %q, want plan", app.deps.agentDef.Name)
	}
	if app.status.Agent != agent.PlanDef.Name {
		t.Fatalf("status.Agent = %q", app.status.Agent)
	}
	if app.status.Dir != "/tmp/ws" {
		t.Fatalf("Dir = %q", app.status.Dir)
	}
}

func TestApp_WithTools_OptionWritesAllTools(t *testing.T) {
	reg := tool.NewRegistry()
	viaOpt := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithTools(reg))
	if viaOpt.deps.allTools != reg {
		t.Fatal("WithTools Option must write allTools")
	}
}

func TestShellDisplayName_DefaultsToSh(t *testing.T) {
	t.Parallel()
	var a App
	if got := shellDisplayName(a); got != "sh" {
		t.Fatalf("empty loginShell = %q, want sh", got)
	}
	a.loginShell = "zsh"
	if got := shellDisplayName(a); got != "zsh" {
		t.Fatalf("loginShell = %q, want zsh", got)
	}
}

func TestApp_WithAgent_SyncsStatusBar(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithAgent(agent.PlanDef))
	if app.status.Agent != agent.PlanDef.Name {
		t.Fatalf("status.Agent = %q, want plan", app.status.Agent)
	}
}

func TestApp_WithPermissionsConfig_SyncsStatusMode(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithPermissionsConfig(
		config.PermissionsConfig{DefaultMode: "ask", Preset: "dont_ask"},
		nil,
	))
	if app.status.Mode != "ask" {
		t.Fatalf("status.Mode = %q, want ask", app.status.Mode)
	}
	if app.status.PermPreset != "dont_ask" {
		t.Fatalf("status.PermPreset = %q, want dont_ask", app.status.PermPreset)
	}
}
