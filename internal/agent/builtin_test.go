package agent_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/bash"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/delete"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/edit"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/glob"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/grep"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/list"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/question"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/read"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/webfetch"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/websearch"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/write"
)

func allToolsRegistry() *tool.Registry {
	reg := tool.NewRegistry()
	reg.Register(read.New())
	reg.Register(write.New())
	reg.Register(edit.New())
	reg.Register(delete.New())
	reg.Register(glob.New())
	reg.Register(grep.New())
	reg.Register(list.New())
	reg.Register(bash.New())
	reg.Register(webfetch.New())
	reg.Register(websearch.New())
	reg.Register(question.New(nil))
	return reg
}

func TestLookup_KnownAgents(t *testing.T) {
	for _, name := range []string{"build", "plan"} {
		def, ok := agent.Lookup(name)
		if !ok {
			t.Errorf("Lookup(%q) returned false", name)
			continue
		}
		if def.Name != name {
			t.Errorf("Lookup(%q).Name = %q, want %q", name, def.Name, name)
		}
	}
}

func TestLookup_UnknownAgent(t *testing.T) {
	_, ok := agent.Lookup("nonexistent")
	if ok {
		t.Error("Lookup(\"nonexistent\") should return false")
	}
}

func TestAll_ContainsBuiltins(t *testing.T) {
	defs := agent.All()
	if len(defs) < 2 {
		t.Fatalf("All() returned %d agents, want at least 2", len(defs))
	}
	names := make(map[string]bool, len(defs))
	for _, d := range defs {
		names[d.Name] = true
	}
	for _, want := range []string{"build", "plan"} {
		if !names[want] {
			t.Errorf("All() does not contain agent %q", want)
		}
	}
}

func TestAll_StableOrder(t *testing.T) {
	// All() must return the same order across calls.
	a := agent.All()
	b := agent.All()
	if len(a) != len(b) {
		t.Fatalf("All() returned different lengths: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].Name != b[i].Name {
			t.Errorf("All()[%d] = %q on first call, %q on second call", i, a[i].Name, b[i].Name)
		}
	}
}

func TestBuildAgent_HasAllTools(t *testing.T) {
	all := allToolsRegistry()
	agentTools := agent.BuildTools(agent.BuildDef, all)

	// Build agent should have all tools (BuildTools returns the full registry).
	if agentTools != all {
		t.Error("BuildTools for build agent should return the full registry unchanged")
	}
}

func TestPlanAgent_OnlyReadOnlyTools(t *testing.T) {
	all := allToolsRegistry()
	planTools := agent.BuildTools(agent.PlanDef, all)

	// Plan agent must NOT have write/edit/delete/bash.
	forbidden := []string{"write", "edit", "delete", "bash"}
	for _, name := range forbidden {
		if _, ok := planTools.Get(name); ok {
			t.Errorf("plan agent tool registry contains forbidden tool %q", name)
		}
	}

	// Plan agent MUST have read-only exploration tools (including web/question).
	required := []string{"read", "glob", "grep", "list", "webfetch", "websearch", "question"}
	for _, name := range required {
		if _, ok := planTools.Get(name); !ok {
			t.Errorf("plan agent tool registry is missing required tool %q", name)
		}
	}
}

func TestBuildTools_NilAllowedTools_ReturnsFull(t *testing.T) {
	all := allToolsRegistry()
	def := agent.BuildDef // AllowedTools == nil
	result := agent.BuildTools(def, all)
	if result != all {
		t.Error("BuildTools with nil AllowedTools should return the original registry")
	}
}

func TestBuildTools_RespectsAllowedList(t *testing.T) {
	all := allToolsRegistry()
	result := agent.BuildTools(agent.PlanDef, all)

	got := result.Tools()
	if len(got) != len(agent.PlanDef.AllowedTools) {
		t.Errorf("BuildTools returned %d tools, want %d", len(got), len(agent.PlanDef.AllowedTools))
	}
}

func TestBuildDef_Mode(t *testing.T) {
	if agent.BuildDef.Mode != agent.ModeBuild {
		t.Errorf("BuildDef.Mode = %q, want %q", agent.BuildDef.Mode, agent.ModeBuild)
	}
}

func TestPlanDef_Mode(t *testing.T) {
	if agent.PlanDef.Mode != agent.ModePlan {
		t.Errorf("PlanDef.Mode = %q, want %q", agent.PlanDef.Mode, agent.ModePlan)
	}
}

func TestAskDef_Mode(t *testing.T) {
	if agent.AskDef.Mode != agent.ModeAsk {
		t.Errorf("AskDef.Mode = %q, want %q", agent.AskDef.Mode, agent.ModeAsk)
	}
}

func TestAll_IncludesAsk(t *testing.T) {
	names := map[string]bool{}
	for _, d := range agent.All() {
		names[d.Name] = true
	}
	for _, want := range []string{"build", "plan", "ask"} {
		if !names[want] {
			t.Errorf("All() missing %q", want)
		}
	}
}

func TestSystemPromptForBuildAgent_ContainsExpected(t *testing.T) {
	all := allToolsRegistry()
	prompt := agent.BuildSystemPromptForAgent(agent.BuildDef, all, "/tmp/ws")

	want := []string{"Ulmi", "Working directory:"}
	for _, s := range want {
		if !strings.Contains(prompt, s) {
			t.Errorf("build prompt missing %q\n---\n%s", s, prompt)
		}
	}
}

func TestSystemPromptForPlanAgent_ContainsPlanInstructions(t *testing.T) {
	all := allToolsRegistry()
	planTools := agent.BuildTools(agent.PlanDef, all)
	prompt := agent.BuildSystemPromptForAgent(agent.PlanDef, planTools, "/tmp/ws")

	want := []string{"plan", "read-only", "Working directory:"}
	for _, s := range want {
		if !strings.Contains(prompt, s) {
			t.Errorf("plan prompt missing %q\n---\n%s", s, prompt)
		}
	}
}
