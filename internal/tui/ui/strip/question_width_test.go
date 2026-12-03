package strip_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

func TestQuestionModel_View_MatchesInputWidth(t *testing.T) {
	const w = 80
	m := strip.NewQuestionModel([]strip.QuestionItem{{
		Question: "Q?",
		Options:  []strip.QuestionOption{{Label: "A"}},
	}}, "", w)
	input := composer.NewInputModel()
	input.SetSize(w, 6)

	qLines := strings.Split(strings.TrimRight(m.View(theme.CatppuccinMocha), "\n"), "\n")
	iLines := strings.Split(strings.TrimRight(input.View(theme.CatppuccinMocha), "\n"), "\n")
	if len(qLines) == 0 || len(iLines) == 0 {
		t.Fatal("expected non-empty views")
	}
	if got, want := lipgloss.Width(qLines[0]), lipgloss.Width(iLines[0]); got != want {
		t.Errorf("question width %d != input width %d", got, want)
	}
}
