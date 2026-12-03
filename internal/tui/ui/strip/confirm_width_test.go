package strip_test

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

func TestConfirmModel_View_MatchesInputWidth(t *testing.T) {
	for _, width := range []int{40, 80, 120, 160} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			t.Parallel()
			input := composer.NewInputModel()
			input.SetSize(width, 6)
			confirm := strip.NewConfirmModel("bash", "go test ./...", 0, 80)
			confirm.SetWidth(width)
			want := lipgloss.Width(input.View(theme.CatppuccinMocha))
			for i, line := range strings.Split(confirm.View(theme.CatppuccinMocha), "\n") {
				if got := lipgloss.Width(line); got != want {
					t.Errorf("line %d width = %d, input width = %d", i, got, want)
				}
			}
		})
	}
}
