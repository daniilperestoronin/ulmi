package kit

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// PickerNormalTitle is the unselected picker row title style.
func PickerNormalTitle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Normal)).PaddingLeft(2)
}

// PickerNormalDesc is the unselected picker row description style.
func PickerNormalDesc(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted)).PaddingLeft(2)
}

// PickerSelectedTitle is the highlighted picker row title style.
func PickerSelectedTitle(th theme.Theme) lipgloss.Style {
	t := th
	return lipgloss.NewStyle().Foreground(lipgloss.Color(t.Primary)).Bold(true).PaddingLeft(1).
		Border(lipgloss.NormalBorder(), false, false, false, true).
		BorderForeground(lipgloss.Color(t.Primary))
}

// PickerSelectedDesc is the highlighted picker row description style.
func PickerSelectedDesc(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Success)).PaddingLeft(2)
}

// PickerBorderStyle is the rounded border used by full-screen picker overlays.
func PickerBorderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Primary)).
		Padding(1, 2)
}

// CompactPickerLine collapses whitespace and truncates text to a single row.
// Bubbles list delegates must render exactly Height() lines; wrapping would
// break pagination and make the overlay overflow.
func CompactPickerLine(s string, maxWidth int) string {
	s = strings.Join(strings.Fields(strings.ReplaceAll(s, "\n", " ")), " ")
	if maxWidth <= 0 {
		return s
	}
	if ANSIStringWidth(s) <= maxWidth {
		return s
	}
	return ansi.Truncate(s, maxWidth, "…")
}

// ANSIStringWidth is the visible cell width of s, ignoring ANSI sequences.
func ANSIStringWidth(s string) int {
	return ansi.StringWidth(s)
}
