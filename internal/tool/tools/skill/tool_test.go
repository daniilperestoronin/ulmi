package skilltool_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/skill"
	skilltool "github.com/daniilperestoronin/ulmi/internal/tool/tools/skill"
)

func TestTool_Run_ActivatesSkill(t *testing.T) {
	c := skill.NewCatalog([]skill.Skill{
		{Name: "lint", Content: "Run golangci-lint."},
	}, nil)
	tool := skilltool.New(c)

	out, err := tool.Run(context.Background(), json.RawMessage(`{"name":"lint"}`))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(out, "golangci-lint") {
		t.Fatalf("output = %q", out)
	}
	if !c.IsActivated("lint") {
		t.Error("expected skill activated in catalog")
	}
}

func TestTool_Run_UnknownSkill(t *testing.T) {
	tool := skilltool.New(skill.NewCatalog(nil, nil))
	_, err := tool.Run(context.Background(), json.RawMessage(`{"name":"nope"}`))
	if err == nil {
		t.Error("expected error for unknown skill")
	}
	if !strings.Contains(err.Error(), "no skills are installed") {
		t.Fatalf("error should hint empty catalog: %v", err)
	}
}

func TestTool_Run_UnknownSkill_ListsAvailable(t *testing.T) {
	tool := skilltool.New(skill.NewCatalog([]skill.Skill{
		{Name: "lint", Content: "lint"},
	}, nil))
	_, err := tool.Run(context.Background(), json.RawMessage(`{"name":"nope"}`))
	if err == nil {
		t.Fatal("expected error for unknown skill")
	}
	if !strings.Contains(err.Error(), "available: lint") {
		t.Fatalf("error should list available skills: %v", err)
	}
}

func TestTool_Description_ListsSkills(t *testing.T) {
	c := skill.NewCatalog([]skill.Skill{
		{Name: "a", Description: "Alpha skill"},
	}, nil)
	tool := skilltool.New(c)
	desc := tool.Description()
	for _, want := range []string{
		"When to use:", "When not to use:", "Behavior and limits:",
		"a", "Alpha skill",
	} {
		if !strings.Contains(desc, want) {
			t.Fatalf("Description missing %q: %q", want, desc)
		}
	}
}

func TestTool_Description_EmptyCatalog(t *testing.T) {
	tool := skilltool.New(skill.NewCatalog(nil, nil))
	desc := tool.Description()
	for _, want := range []string{
		"When not to use:", "No skills are installed",
	} {
		if !strings.Contains(desc, want) {
			t.Fatalf("Description missing %q: %q", want, desc)
		}
	}
}
