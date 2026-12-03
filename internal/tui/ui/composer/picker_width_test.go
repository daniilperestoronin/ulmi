package composer_test

import (
	"fmt"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

func TestInlinePicker_View_MatchesInputWidth(t *testing.T) {
	for _, width := range []int{40, 80, 120, 160} {
		for _, empty := range []bool{false, true} {
			t.Run(fmt.Sprintf("width=%d/empty=%t", width, empty), func(t *testing.T) {
				t.Parallel()
				input := composer.NewInputModel()
				input.SetSize(width, 6)
				picker := kit.NewInlinePicker()
				picker.SetSize(80)
				picker.SetSize(width)
				picker.SetEmptyMessage("No matches")
				if !empty {
					picker.SetItems([]kit.InlinePickerItem{{Label: "/help", Description: "Show help"}})
				}
				want := lipgloss.Width(input.View(theme.CatppuccinMocha))
				for i, line := range strings.Split(picker.View(theme.CatppuccinMocha), "\n") {
					if got := lipgloss.Width(line); got != want {
						t.Errorf("line %d width = %d, input width = %d", i, got, want)
					}
				}
			})
		}
	}
}
