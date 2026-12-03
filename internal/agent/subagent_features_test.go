package agent_test

import (
	"context"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
)

type stubRunner struct {
	answer string
}

func (s *stubRunner) Run(_ context.Context, _ string) (string, error) {
	return s.answer, nil
}

func TestGradedRun_PassOnFirstRound(t *testing.T) {
	impl := &stubRunner{answer: "implemented"}
	ver := &stubRunner{answer: "PASS\nlooks good"}

	got, err := agent.GradedRun(context.Background(), impl, ver, "do task", "tests pass", 2)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "implemented" {
		t.Errorf("got %q, want implemented", got)
	}
}

func TestGradedRun_FailAfterMaxRounds(t *testing.T) {
	impl := &stubRunner{answer: "attempt"}
	ver := &stubRunner{answer: "FAIL\nneeds work"}

	_, err := agent.GradedRun(context.Background(), impl, ver, "do task", "tests pass", 1)
	if err == nil {
		t.Fatal("expected error after failed grading")
	}
}

func TestSubagentCatalog_BuiltinPresets(t *testing.T) {
	c := agent.NewSubagentCatalog(nil)
	names := c.Names()
	if len(names) < 4 {
		t.Fatalf("expected at least 4 visible presets, got %v", names)
	}
	if _, ok := c.Lookup("explore"); !ok {
		t.Fatal("explore preset missing")
	}
	if _, ok := c.Lookup("lsp-explore"); !ok {
		t.Fatal("lsp-explore preset missing")
	}
}

func TestExplorePreset_IncludesTaskTool(t *testing.T) {
	c := agent.NewSubagentCatalog(nil)
	def, ok := c.Lookup("explore")
	if !ok {
		t.Fatal("explore missing")
	}
	found := false
	for _, name := range def.AllowedTools {
		if name == "task" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("explore must include task for nested spawning, got %v", def.AllowedTools)
	}
}

func TestTaskPolicy_CustomRules(t *testing.T) {
	p := agent.NewTaskPolicy(config.TaskPermissionsConfig{
		Rules: []config.TaskPermissionRule{
			{Pattern: "verifier", Allow: false},
		},
	})
	if p.Allow("verifier") {
		t.Fatal("expected verifier to be denied")
	}
	if !p.Allow("explore") {
		t.Fatal("expected explore to be allowed")
	}
}

func TestTaskPolicy_DenyWildcard(t *testing.T) {
	p := agent.NewTaskPolicy(config.TaskPermissionsConfig{
		Rules: []config.TaskPermissionRule{
			{Pattern: "explore", Allow: true},
			{Pattern: "*", Allow: false},
		},
	})
	if !p.Allow("explore") {
		t.Fatal("explore should be allowed")
	}
	if p.Allow("implementer") {
		t.Fatal("implementer should be denied")
	}
}

func TestBuildTaskToolDescription_IncludesPresets(t *testing.T) {
	desc := agent.BuildTaskToolDescription(agent.NewSubagentCatalog(nil))
	if !strings.Contains(desc, "explore") {
		t.Fatalf("description missing explore preset: %q", desc)
	}
}

func TestBuildTaskToolDescription_DiscouragesTrivialListing(t *testing.T) {
	desc := agent.BuildTaskToolDescription(agent.NewSubagentCatalog(nil))
	for _, want := range []string{"When not to use:", "`list`", "Greenfield", "`grep`", "2–3 known files"} {
		if !strings.Contains(desc, want) {
			t.Fatalf("description missing %q: %q", want, desc)
		}
	}
}

func TestExplorePreset_DiscouragesTrivialListing(t *testing.T) {
	c := agent.NewSubagentCatalog(nil)
	def, ok := c.Lookup("explore")
	if !ok {
		t.Fatal("explore missing")
	}
	if !strings.Contains(def.Description, "greenfield") {
		t.Fatalf("explore description should discourage greenfield tasks: %q", def.Description)
	}
	if !strings.Contains(def.SystemPrompt, "Do not walk the whole tree") {
		t.Fatalf("explore system prompt should discourage full-tree walks: %q", def.SystemPrompt)
	}
	if !strings.Contains(def.SystemPrompt, "Stay inside the Working directory") {
		t.Fatalf("explore system prompt should pin workspace: %q", def.SystemPrompt)
	}
}
