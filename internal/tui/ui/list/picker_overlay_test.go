package list_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func TestSkillsModel_View_ShowsMetadataAndHelp(t *testing.T) {
	longDesc := strings.Repeat("Creates secure archives of moderation artifacts. ", 6)
	all := make([]skill.Skill, 7)
	for i := range all {
		all[i] = skill.Skill{
			Name:        "skill-" + string(rune('a'+i)),
			Description: longDesc,
			Globs:       []string{"**/*.md"},
		}
	}

	m := list.NewSkillsModel(all, nil)
	m.SetSize(100, 30)
	out := m.View(theme.CatppuccinMocha)
	plain := ansi.Strip(out)

	if !strings.Contains(plain, "sco") {
		t.Errorf("expected scoped metadata tag, got:\n%s", plain)
	}
	if !strings.Contains(plain, "↑/k") {
		t.Errorf("expected list help footer, got:\n%s", plain)
	}
	if lipgloss.Height(out) > 32 {
		t.Errorf("overlay height %d is unexpectedly large", lipgloss.Height(out))
	}
	assertPickerBorderIntact(t, out)
}

func TestPickerOverlay_EmptyAndPopulatedSameFrameSize(t *testing.T) {
	const w, h = 100, 30

	longDesc := strings.Repeat("Creates secure archives of moderation artifacts. ", 6)
	populated := list.NewSkillsModel([]skill.Skill{{
		Name: "artifact-archiver", Description: longDesc,
	}}, nil)
	populated.SetSize(w, h)

	empty := list.NewSkillsModel(nil, nil)
	empty.SetSize(w, h)

	popOut := populated.View(theme.CatppuccinMocha)
	emptyOut := empty.View(theme.CatppuccinMocha)

	if lipgloss.Width(popOut) != lipgloss.Width(emptyOut) {
		t.Errorf("width mismatch: populated=%d empty=%d", lipgloss.Width(popOut), lipgloss.Width(emptyOut))
	}
	if lipgloss.Height(popOut) != lipgloss.Height(emptyOut) {
		t.Errorf("height mismatch: populated=%d empty=%d", lipgloss.Height(popOut), lipgloss.Height(emptyOut))
	}
	assertPickerBorderIntact(t, popOut)
	assertPickerBorderIntact(t, emptyOut)
}

func assertPickerBorderIntact(t *testing.T, out string) {
	t.Helper()
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) < 3 {
		t.Fatalf("overlay too short (%d lines)", len(lines))
	}

	wantW := lipgloss.Width(lines[0])
	for i, line := range lines {
		gotW := lipgloss.Width(line)
		if gotW != wantW {
			t.Errorf("line %d width %d != frame width %d: %q", i, gotW, wantW, ansi.Strip(line))
		}
	}

	top := ansi.Strip(lines[0])
	if !strings.ContainsAny(top, "╮┐") {
		t.Errorf("missing top-right corner: %q", top)
	}
	bottom := ansi.Strip(lines[len(lines)-1])
	if !strings.ContainsAny(bottom, "╯┘") {
		t.Errorf("missing bottom-right corner: %q", bottom)
	}
}
