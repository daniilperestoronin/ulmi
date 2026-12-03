package chat

import (
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"charm.land/lipgloss/v2"
)

func todoPendingStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Normal))
}

func todoInProgressStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Info)).
		Bold(true)
}

func todoCompletedStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Muted)).
		Strikethrough(true)
}

func todoCancelledStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Muted)).
		Strikethrough(true)
}

func todoIconStyle() lipgloss.Style {
	return lipgloss.NewStyle().Width(2)
}

func todoBlockStyle() lipgloss.Style {
	return lipgloss.NewStyle().PaddingLeft(chatContentIndent)
}
func todoIcon(status string) string {
	switch status {
	case TodoPending:
		return "○"
	case TodoInProgress:
		return "●"
	case TodoCompleted:
		return "✓"
	case TodoCancelled:
		return "⊘"
	default:
		return "○"
	}
}
func todoItemStyle(th theme.Theme, status string) lipgloss.Style {
	switch status {
	case TodoInProgress:
		return todoInProgressStyle(th)
	case TodoCompleted:
		return todoCompletedStyle(th)
	case TodoCancelled:
		return todoCancelledStyle(th)
	default:
		return todoPendingStyle(th)
	}
}
func formatTodoHeader(items []TodoItem) string {
	if len(items) == 0 {
		return "Todo list cleared"
	}
	done := countCompletedTodos(items)
	return fmt.Sprintf("Todo · %d/%d done", done, len(items))
}

// renderTodoCard renders a borderless todo list from a compact JSON body.
func (m *ChatModel) renderTodoCard(th theme.Theme, body string, isError bool) string {
	if isError {
		return m.renderErrorCard("todo", body, th)
	}

	items, err := ParseTodoItems(body)
	if err != nil {
		return chatToolResultStyle(th).Render(body)
	}

	blockWidth := m.width - chatContentIndent
	if blockWidth < 1 {
		blockWidth = 1
	}
	// "  icon  text" — two spaces, 2-char icon, two spaces.
	textWidth := blockWidth - 6
	if textWidth < 1 {
		textWidth = 1
	}
	header := cardFilenameStyle(th).Render(formatTodoHeader(items))

	var sb strings.Builder
	sb.WriteString(header)
	if len(items) == 0 {
		sb.WriteString("\n")
		sb.WriteString(cardIconStyle(th).Render("(no items)"))
	} else {
		for _, item := range items {
			sb.WriteString("\n")
			icon := todoIconStyle().Render(todoIcon(item.Status))
			text := todoItemStyle(th, item.Status).Width(textWidth).Render(item.Text)
			fmt.Fprintf(&sb, "  %s  %s", icon, text)
		}
	}

	return todoBlockStyle().Width(blockWidth).Render(strings.TrimRight(sb.String(), "\n"))
}
