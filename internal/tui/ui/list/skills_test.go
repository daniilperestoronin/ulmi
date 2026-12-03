package list_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func TestSkillsModel_View_EmptyState(t *testing.T) {
	m := list.NewSkillsModel(nil, nil)
	m.SetSize(80, 24)

	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "No skills found") {
		t.Errorf("expected empty-state message, got %q", out)
	}
}

func TestSkillsModel_View_ShowsSkills(t *testing.T) {
	all := []skill.Skill{
		{Name: "go-testing", Description: "Go test conventions", Globs: []string{"**/*_test.go"}},
		{Name: "api", Description: "API rules"},
	}
	active := []skill.Skill{all[0]}

	m := list.NewSkillsModel(all, active)
	m.SetSize(120, 40)

	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "go-testing") {
		t.Errorf("expected go-testing in view, got %q", out)
	}
	if !strings.Contains(out, "api") {
		t.Errorf("expected api in view, got %q", out)
	}
}

func TestSkillsModel_SelectSkill(t *testing.T) {
	all := []skill.Skill{{Name: "lint", Description: "Lint rules"}}
	m := list.NewSkillsModel(all, nil)
	m.SetSize(80, 24)

	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "enter"})
	if cmd == nil {
		t.Fatal("expected select command")
	}
	msg := cmd()
	sel, ok := msg.(list.SkillSelectedMsg)
	if !ok {
		t.Fatalf("expected SkillSelectedMsg, got %T", msg)
	}
	if sel.SkillName != "lint" {
		t.Errorf("skill = %q, want lint", sel.SkillName)
	}
}

func TestSkillsModel_ToggleSkill(t *testing.T) {
	all := []skill.Skill{{Name: "lint", Description: "Lint rules"}}
	m := list.NewSkillsModel(all, nil)
	m.SetSize(80, 24)

	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "space"})
	if cmd == nil {
		t.Fatal("expected toggle command")
	}
	msg := cmd()
	toggle, ok := msg.(list.SkillToggleMsg)
	if !ok {
		t.Fatalf("expected SkillToggleMsg, got %T", msg)
	}
	if toggle.SkillName != "lint" {
		t.Errorf("skill = %q, want lint", toggle.SkillName)
	}
}

func TestSkillsModel_Close(t *testing.T) {
	all := []skill.Skill{{Name: "lint"}}
	m := list.NewSkillsModel(all, nil)
	m.SetSize(80, 24)

	_, cmd := m.Update(tea.KeyPressMsg{Code: -1, Text: "q"})
	if cmd == nil {
		t.Fatal("expected close command")
	}
	msg := cmd()
	if _, ok := msg.(list.SkillPickerClosedMsg); !ok {
		t.Errorf("expected SkillPickerClosedMsg, got %T", msg)
	}
}

func TestSkillsModel_View_PaginatesManySkills(t *testing.T) {
	longDesc := strings.Repeat("Creates secure archives of moderation artifacts. ", 8)
	all := make([]skill.Skill, 12)
	for i := range all {
		all[i] = skill.Skill{
			Name:        fmt.Sprintf("skill-%02d", i),
			Description: longDesc,
		}
	}

	m := list.NewSkillsModel(all, nil)
	m.SetSize(80, 24)
	out := m.View(theme.CatppuccinMocha)

	if !strings.Contains(out, "skill-00") {
		t.Fatal("expected first skill in view")
	}
	if strings.Contains(out, "skill-11") {
		t.Error("expected last skill to be on a later page, not visible on first page")
	}
}
