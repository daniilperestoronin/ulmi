package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tokencounter"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/question"
)

func TestEmptySessionContextBreakdown(t *testing.T) {
	reg := productionTools(t)
	prompt := agent.BuildSystemPromptForAgent(agent.BuildDef, reg, "/tmp/ws")
	counter := tokencounter.New("ollama/qwen2-coder")

	sysTok := counter.EstimateMessages([]llm.Message{{Role: llm.RoleSystem, Content: prompt}})
	raw, err := json.Marshal(reg.Definitions())
	if err != nil {
		t.Fatal(err)
	}
	toolsTok := counter.Estimate(string(raw))
	total := sysTok + toolsTok

	t.Logf("empty session: system=%d tools=%d total=%d (%d tools, %d chars JSON)",
		sysTok, toolsTok, total, len(reg.Definitions()), len(raw))

	if strings.Contains(prompt, "When to use:") || strings.Contains(prompt, "When not to use:") {
		t.Error("system prompt still embeds full tool description.md")
	}
	if sysTok > toolsTok {
		t.Errorf("system prompt (%d) should be smaller than tool schemas (%d)", sysTok, toolsTok)
	}
	// ~8.5k is the current honest payload (tool docs + schemas). 12k+ means
	// descriptions are being counted twice again.
	if total > 12_000 {
		t.Errorf("empty-session estimate %d looks double-counted", total)
	}
	if total < 3_000 {
		t.Errorf("empty-session estimate %d is implausibly low", total)
	}
}

func TestEmptySession_PrefixByteStable(t *testing.T) {
	reg := productionTools(t)
	ws := "/tmp/ulmi-ws"
	p1 := agent.BuildSystemPromptForWorkspace(agent.BuildDef, reg, ws)
	p2 := agent.BuildSystemPromptForWorkspace(agent.BuildDef, reg, ws)
	if p1 != p2 {
		t.Fatal("system prompt must be byte-identical across rebuilds")
	}
	d1, err := json.Marshal(reg.Definitions())
	if err != nil {
		t.Fatal(err)
	}
	d2, err := json.Marshal(reg.Definitions())
	if err != nil {
		t.Fatal(err)
	}
	if string(d1) != string(d2) {
		t.Fatal("tool definitions JSON must be byte-identical across calls")
	}
}

func productionTools(t *testing.T) *tool.Registry {
	t.Helper()
	reg := buildToolRegistry(nil)
	rt := agent.NewRuntime(agent.RuntimeConfig{
		AllTools: reg,
		Catalog:  agent.NewSubagentCatalog(nil),
	})
	reg.Register(agent.NewTaskTool(rt))
	reg.Register(agent.NewTaskSteerTool(nil))
	reg.Register(agent.NewTaskCancelTool(nil))
	reg.Register(question.New(nil))
	return reg
}
