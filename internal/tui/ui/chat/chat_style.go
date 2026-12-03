package chat

import (
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// Chat styles are computed at render time from the palette passed into View.
// The terminal-level background (tea.View.BackgroundColor) provides the base
// background, so individual styles only set foreground colors.

// chatContentIndent is the left margin shared by message text, tool calls, and cards.
const chatContentIndent = 2

func chatUserLabel(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Primary)).Bold(true)
}

func chatAssistantLabel(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Success)).Bold(true)
}

func chatThinkingBorderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Muted)).
		Padding(0, 1).
		MarginLeft(chatContentIndent)
}

func chatThinkingHeaderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Muted)).
		Bold(true).Italic(true)
}

func chatThinkingBodyStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Muted)).
		Italic(true)
}

func chatToolCallStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Accent)).PaddingLeft(chatContentIndent).Italic(true)
}

func chatToolResultStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Success)).PaddingLeft(chatContentIndent)
}

func chatToolErrorStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Error)).PaddingLeft(chatContentIndent)
}

func chatDiffRemovePrefixStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Error)).Bold(true)
}

func chatDiffAddPrefixStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Success)).Bold(true)
}

func chatDiffHeaderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted)).Italic(true)
}

func chatDiffGutterStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted))
}

func chatMsgStyle() lipgloss.Style {
	return lipgloss.NewStyle().PaddingLeft(chatContentIndent)
}

func chatSpinnerStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Info)).PaddingLeft(chatContentIndent)
}

func chatUsageStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted)).PaddingLeft(chatContentIndent)
}

func dimPlainStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted))
}

// ── Card styles ───────────────────────────────────────────────────────────────

func cardBorderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Border)).
		Padding(0, 1).
		MarginLeft(chatContentIndent)
}

func cardFilenameStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Normal)).Bold(true)
}

func cardIconStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted))
}

func cardBadgeAddStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Success)).Bold(true)
}

func cardBadgeRemoveStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Error)).Bold(true)
}

func cardContextLineStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Normal))
}

func cardSeparatorStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Border))
}

func cardOpenHintStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Accent)).
		Underline(true)
}

func cardErrorBorderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Error)).
		Padding(0, 1).
		MarginLeft(chatContentIndent)
}

// Bash-card chrome is duplicated from ui/strip so chat does not import strip.
func termHeaderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Accent)).
		Bold(true)
}

func termCommandStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Normal))
}

func termExitOKStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Success))
}

func termExitErrStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Error))
}
