package skill_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/skill"
)

func TestCatalog_ActivateAndInject(t *testing.T) {
	all := []skill.Skill{
		{Name: "go-testing", Description: "Go tests", Content: "Use table-driven tests.", Priority: 10},
		{Name: "deploy", Description: "Deploy", Content: "Run deploy.sh", Globs: []string{"**/deploy/**"}},
	}
	c := skill.NewCatalog(all, []string{"deploy"})

	if _, err := c.Activate("go-testing"); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	got := c.Inject("base prompt")
	if !strings.Contains(got, "# Available Skills") {
		t.Error("expected catalog section")
	}
	if !strings.Contains(got, "**go-testing**") {
		t.Error("expected go-testing in catalog")
	}
	if !strings.Contains(got, "[glob: matched]") {
		t.Error("expected deploy glob matched tag")
	}
	if !strings.Contains(got, "# Active Skill Instructions") {
		t.Error("expected active section")
	}
	if !strings.Contains(got, "table-driven") {
		t.Error("expected active body")
	}
	if !strings.HasSuffix(strings.TrimSpace(got), "base prompt") {
		t.Error("expected base prompt at end")
	}
}

func TestCatalog_ActivateUnknown(t *testing.T) {
	c := skill.NewCatalog([]skill.Skill{{Name: "a"}}, nil)
	if _, err := c.Activate("missing"); err == nil {
		t.Error("expected error for unknown skill")
	}
}

func TestCatalog_Deactivate(t *testing.T) {
	c := skill.NewCatalog([]skill.Skill{{Name: "a", Content: "body"}}, nil)
	_, _ = c.Activate("a")
	c.Deactivate("a")
	if c.IsActivated("a") {
		t.Error("expected deactivated")
	}
	got := c.Inject("base")
	if strings.Contains(got, "Active Skill Instructions") {
		t.Error("active section should be absent")
	}
}

func TestCatalog_Search(t *testing.T) {
	c := skill.NewCatalog([]skill.Skill{
		{Name: "go-testing", Description: "Go test conventions"},
		{Name: "deploy", Description: "Production deploy"},
	}, nil)

	got := c.Search("deploy")
	if len(got) != 1 || got[0].Name != "deploy" {
		t.Fatalf("Search(deploy) = %v", got)
	}
}

func TestCatalog_ActivatedSortedByPriority(t *testing.T) {
	c := skill.NewCatalog([]skill.Skill{
		{Name: "low", Priority: 1, Content: "l"},
		{Name: "high", Priority: 100, Content: "h"},
	}, nil)
	_, _ = c.Activate("low")
	_, _ = c.Activate("high")
	active := c.Activated()
	if len(active) != 2 || active[0].Name != "high" {
		t.Fatalf("Activated() = %v, want high first", active)
	}
}

func TestInjectCatalog_Tags(t *testing.T) {
	skills := []skill.Skill{
		{Name: "manual"},
		{Name: "scoped", Globs: []string{"*.go"}},
		{Name: "matched", Globs: []string{"*.go"}},
	}
	glob := map[string]bool{"matched": true}
	got := skill.InjectCatalog(skills, glob)
	if !strings.Contains(got, "[manual]") {
		t.Error("expected manual tag")
	}
	if !strings.Contains(got, "[glob: scoped]") {
		t.Error("expected scoped tag")
	}
	if !strings.Contains(got, "[glob: matched]") {
		t.Error("expected matched tag")
	}
}

func TestCatalog_PromptBlock_OmitsBasePrompt(t *testing.T) {
	c := skill.NewCatalog([]skill.Skill{{Name: "a", Description: "d"}}, nil)
	block := c.PromptBlock()
	if !strings.Contains(block, "# Available Skills") {
		t.Fatalf("PromptBlock: %s", block)
	}
	if strings.Contains(block, "base prompt") {
		t.Fatal("PromptBlock must not include a caller prompt")
	}
	if got := c.Inject("base prompt"); !strings.HasSuffix(strings.TrimSpace(got), "base prompt") {
		t.Fatalf("Inject should still append the base prompt: %s", got)
	}
}
