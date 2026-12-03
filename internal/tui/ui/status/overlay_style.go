package status

import (
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

func detailsTitleStyle(th theme.Theme) lipgloss.Style {
	t := th
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(t.Normal)).Background(lipgloss.Color(t.StatusBarBg))
}
func detailsBoxStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Primary)).
		PaddingLeft(2).PaddingRight(2).PaddingTop(1).PaddingBottom(1)
}
func detailsLabelStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted))
}
func detailsValueStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Normal))
}
func detailsHighlightStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Primary)).Bold(true)
}
func helpSectionStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Warning)).Bold(true)
}
