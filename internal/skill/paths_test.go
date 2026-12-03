package skill_test

import (
	"encoding/json"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/skill"
)

func TestExtractToolPaths_ReadSingle(t *testing.T) {
	t.Parallel()
	raw := json.RawMessage(`{"path":"internal/foo.go"}`)
	got := skill.ExtractToolPaths("read", raw)
	if len(got) != 1 || got[0] != "internal/foo.go" {
		t.Fatalf("ExtractToolPaths = %v", got)
	}
}

func TestExtractToolPaths_ReadMultiple(t *testing.T) {
	t.Parallel()
	raw := json.RawMessage(`{"paths":[{"path":"a.go"},{"path":"b.go"}]}`)
	got := skill.ExtractToolPaths("read", raw)
	if len(got) != 2 {
		t.Fatalf("ExtractToolPaths = %v", got)
	}
}

func TestExtractToolPaths_Write(t *testing.T) {
	t.Parallel()
	raw := json.RawMessage(`{"path":"out.txt","content":"hi"}`)
	got := skill.ExtractToolPaths("write", raw)
	if len(got) != 1 || got[0] != "out.txt" {
		t.Fatalf("ExtractToolPaths = %v", got)
	}
}

func TestExtractToolPaths_UnknownTool(t *testing.T) {
	t.Parallel()
	raw := json.RawMessage(`{"path":"x"}`)
	if got := skill.ExtractToolPaths("bash", raw); len(got) != 0 {
		t.Fatalf("ExtractToolPaths = %v, want empty", got)
	}
}

func TestMatchForAutoActivation_SkipsExplicitOnly(t *testing.T) {
	t.Parallel()
	skills := []skill.Skill{
		{Name: "auto", Globs: []string{"**/*.go"}},
		{Name: "manual", Globs: []string{"**/*.go"}, DisableModelInvocation: true},
	}
	got := skill.MatchForAutoActivation(skills, []string{"main.go"}, func(string) bool { return false })
	if len(got) != 1 || got[0].Name != "auto" {
		t.Fatalf("MatchForAutoActivation = %v", got)
	}
}

func TestParseSkillBytes_DisableModelInvocation(t *testing.T) {
	t.Parallel()
	const src = `---
name: deploy
description: Deploy only
disable-model-invocation: true
---

Deploy steps.
`
	s, err := skill.ParseSkillBytes([]byte(src), "deploy.md")
	if err != nil {
		t.Fatalf("ParseSkillBytes: %v", err)
	}
	if !s.DisableModelInvocation {
		t.Error("expected disable-model-invocation true")
	}
}
