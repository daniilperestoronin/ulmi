package strip

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// RetryConfirmedMsg is emitted when the user presses [r] to retry.
type RetryConfirmedMsg struct{}

// RetryDismissedMsg is emitted when the user presses [esc] / [n] to dismiss.
type RetryDismissedMsg struct{}

func retryBorderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Warning)).
		Padding(1, 3)
}
func retryTitleStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Warning)).
		Bold(true)
}
func retryErrStyle(th theme.Theme) lipgloss.Style {
	t := th
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.Normal)).
		Background(lipgloss.Color(t.StatusBarBg)).
		Padding(0, 1)
}
func retryHintStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted))
}
func retryKeyStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Warning)).
		Bold(true)
}
func retryDismissKeyStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Muted)).
		Bold(true)
}

// RetryConfirmModel is an inline dialog shown in the chat when a stream fails
// after all automatic retries. It mirrors the ConfirmModel pattern.
type RetryConfirmModel struct {
	errText string
	width   int
}

// NewRetryConfirmModel creates a retry dialog for the given error message.
func NewRetryConfirmModel(errText string, width int) RetryConfirmModel {
	return RetryConfirmModel{errText: errText, width: width}
}

// SetWidth updates the rendering width.
func (m *RetryConfirmModel) SetWidth(w int) { m.width = w }

// Init satisfies tea.Model.
func (m RetryConfirmModel) Init() tea.Cmd { return nil }

// Update handles key presses and emits RetryConfirmedMsg or RetryDismissedMsg.
func (m RetryConfirmModel) Update(msg tea.Msg) (RetryConfirmModel, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch kp.String() {
	case "r", "R":
		return m, func() tea.Msg { return RetryConfirmedMsg{} }
	case "n", "N", "esc":
		return m, func() tea.Msg { return RetryDismissedMsg{} }
	}
	return m, nil
}

// View renders the retry dialog.
func (m RetryConfirmModel) View(th theme.Theme) string {
	maxW := m.width - 8
	if maxW < 40 {
		maxW = 40
	}

	errText := m.errText
	if len(errText) > maxW-4 {
		errText = errText[:maxW-7] + "..."
	}

	var sb strings.Builder

	sb.WriteString(retryTitleStyle(th).Render("⚠  Request Failed"))
	sb.WriteString("\n\n")
	sb.WriteString(retryHintStyle(th).Render("The request could not be completed:") + "\n\n")
	sb.WriteString(retryErrStyle(th).Width(maxW).Render(errText))
	sb.WriteString("\n\n")

	retryPart := retryKeyStyle(th).Render("[r]") + " Retry"
	dismissPart := retryDismissKeyStyle(th).Render("[esc]") + " Dismiss"
	sb.WriteString(retryPart + "    " + dismissPart)

	return retryBorderStyle(th).Width(maxW + 6).Render(sb.String())
}
