package composer_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/slash"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
)

func TestDollarPickerModel_View_Empty(t *testing.T) {
	m := composer.NewDollarPickerModel()
	if m.View(theme.CatppuccinMocha) != "" {
		t.Errorf("expected empty view, got %q", m.View(theme.CatppuccinMocha))
	}
}

func TestDollarPickerModel_View_NoSkills(t *testing.T) {
	m := composer.NewDollarPickerModel()
	m.SetSize(80)
	m.SetMatches(nil)

	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "No active skills") {
		t.Errorf("expected empty-state message, got %q", out)
	}
	if m.Height() == 0 {
		t.Error("empty-state picker should occupy layout height")
	}
	if _, ok := m.Selected(); ok {
		t.Error("Selected() should be false when there are no skills")
	}
}

func TestDollarPickerModel_Clear_ResetsHeight(t *testing.T) {
	m := composer.NewDollarPickerModel()
	m.SetSize(80)
	m.SetMatches(nil)
	if m.Height() == 0 {
		t.Fatal("expected empty-state height before Clear")
	}
	m.Clear()
	if m.Height() != 0 {
		t.Fatalf("Clear() Height() = %d, want 0", m.Height())
	}
	if m.View(theme.CatppuccinMocha) != "" {
		t.Fatalf("Clear() View() = %q, want empty", m.View(theme.CatppuccinMocha))
	}
}

func TestDollarPickerModel_View_ShowsSkills(t *testing.T) {
	m := composer.NewDollarPickerModel()
	m.SetMatches([]skill.Skill{
		{Name: "go-testing", Description: "Go test conventions"},
		{Name: "deploy", Description: "Deploy workflow"},
	})
	m.SetSize(80)

	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "$go-testing") {
		t.Errorf("expected $go-testing in view, got %q", out)
	}
	if !strings.Contains(out, "$deploy") {
		t.Errorf("expected $deploy in view, got %q", out)
	}
	if strings.Contains(out, "No active skills") {
		t.Error("populated picker should not show empty-state message")
	}
}

func TestDollarPickerModel_Selected(t *testing.T) {
	m := composer.NewDollarPickerModel()
	m.SetMatches([]skill.Skill{{Name: "lint"}})
	s, ok := m.Selected()
	if !ok || s.Name != "lint" {
		t.Fatalf("Selected() = (%v, %v)", s, ok)
	}
}

func TestDollarPickerModel_MoveDown(t *testing.T) {
	m := composer.NewDollarPickerModel()
	m.SetMatches([]skill.Skill{{Name: "a"}, {Name: "b"}})
	m.MoveDown()
	s, _ := m.Selected()
	if s.Name != "b" {
		t.Fatalf("after MoveDown, selected = %q", s.Name)
	}
}

func TestDollarPickerModel_MatchesSlashLayout(t *testing.T) {
	slashPicker := composer.NewSlashPickerModel()
	dollarPicker := composer.NewDollarPickerModel()
	slashPicker.SetSize(100)
	dollarPicker.SetSize(100)

	slashPicker.SetMatches([]slash.Command{
		{Name: "help", Description: "Show all commands and keybindings"},
	})
	dollarPicker.SetMatches([]skill.Skill{
		{Name: "help", Description: "Show all commands and keybindings"},
	})

	if slashPicker.Height() != dollarPicker.Height() {
		t.Fatalf("height mismatch: slash=%d dollar=%d", slashPicker.Height(), dollarPicker.Height())
	}
}
