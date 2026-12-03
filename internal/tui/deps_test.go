package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/mention"
	"github.com/daniilperestoronin/ulmi/internal/mention/index"
	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestApp_New_AllocatesDeps(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	if app.deps == nil {
		t.Fatal("New must allocate deps")
	}
	if app.deps.provider == nil {
		t.Fatal("New must store provider on deps")
	}
	if app.deps.model != "ollama/qwen3" {
		t.Fatalf("model = %q", app.deps.model)
	}
	if app.deps.agentDef.Name != agent.BuildDef.Name {
		t.Fatalf("agentDef = %q, want BuildDef", app.deps.agentDef.Name)
	}
}

func TestApp_WithTools_MutatesSharedDeps(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	orig := app.deps
	next := applyOpt(app, WithTools(tool.NewRegistry()))
	if next.deps != orig {
		t.Fatal("WithTools must mutate deps, not replace the pointer")
	}
	if orig.allTools == nil {
		t.Fatal("WithTools must write allTools on the shared deps")
	}
}

func TestApp_WithTools_WritesDeps(t *testing.T) {
	reg := tool.NewRegistry()
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithTools(reg))
	if app.deps.allTools != reg {
		t.Fatal("WithTools must write allTools on deps")
	}
	if app.deps.tools == nil {
		t.Fatal("WithTools must build the active tool registry on deps")
	}
}

func TestApp_WithAgent_WritesDeps(t *testing.T) {
	reg := tool.NewRegistry()
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil,
		WithTools(reg),
		WithAgent(agent.PlanDef),
	)
	if app.deps.agentDef.Name != agent.PlanDef.Name {
		t.Fatalf("agentDef = %q, want plan", app.deps.agentDef.Name)
	}
	if app.status.Agent != agent.PlanDef.Name {
		t.Fatalf("status.Agent = %q", app.status.Agent)
	}
}

func TestApp_WithOptionalDeps_WritePointerHeldFields(t *testing.T) {
	idx := index.New(".")
	resolver := mention.NewResolver(".")
	cat := skill.NewCatalog(nil, nil)
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil,
		WithFileIndex(idx),
		WithMentionResolver(resolver),
		WithSkillCatalog(cat),
		WithAgentRegistry(agent.NewRegistry()),
	)
	if app.deps.fileIndex != idx {
		t.Fatal("WithFileIndex must write deps.fileIndex")
	}
	if app.deps.mentionResolver != resolver {
		t.Fatal("WithMentionResolver must write deps.mentionResolver")
	}
	if app.deps.skillCatalog != cat {
		t.Fatal("WithSkillCatalog must write deps.skillCatalog")
	}
	if app.deps.agentReg == nil {
		t.Fatal("WithAgentRegistry must write deps.agentReg")
	}
}

func TestApp_Update_AliasesDepsPointer(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	orig := app.deps
	m, _ := app.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	next, ok := m.(App)
	if !ok {
		t.Fatal("Update must return App")
	}
	if next.deps != orig {
		t.Fatal("Update must alias deps, not replace the pointer")
	}
}

func TestNewDeps_DefaultsBuildAgent(t *testing.T) {
	t.Parallel()

	d := newDeps(streamBufMockProvider{}, "m", nil)
	if d == nil {
		t.Fatal("newDeps must return a non-nil Deps")
	}
	if d.provider == nil || d.model != "m" {
		t.Fatal("newDeps must store provider and model")
	}
	if d.agentDef.Name != agent.BuildDef.Name {
		t.Fatalf("default agent = %q", d.agentDef.Name)
	}
}
