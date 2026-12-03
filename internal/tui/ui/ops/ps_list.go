package ops

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

func (m PsModel) updateList(kp tea.KeyPressMsg) (PsModel, tea.Cmd) {
	switch kp.String() {
	case "esc", "q", "ctrl+c":
		return m, func() tea.Msg { return PsClosedMsg{} }
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.sessions)-1 {
			m.cursor++
		}
	case "enter", "l":
		if len(m.sessions) > 0 {
			m.mode = psModeAttach
			m.attachDraft = ""
		}
	case " ", "space":
		if len(m.sessions) > 0 {
			m.mode = psModePeek
		}
	case "x":
		if s := m.selected(); s != nil && s.Status == ShellRunning {
			id := s.ID
			return m, func() tea.Msg { return PsKillMsg{ID: id} }
		}
	case "r":
		return m, func() tea.Msg { return PsRefreshMsg{} }
	}
	return m, nil
}

func (m PsModel) viewList(th theme.Theme) string {
	title := "Shell Sessions"
	emptyHint := "Agent bash and ! commands appear here  ·  Space peek  Enter attach  q close"
	if len(m.sessions) == 0 {
		return kit.PickerEmptyPanel(th, title, "No shell sessions yet.", emptyHint, m.width, m.height)
	}

	frame := kit.ComputePickerFrame(m.width, m.height)
	var b strings.Builder
	b.WriteString(kit.PickerPanelTitle(th, title))
	b.WriteString("\n\n")

	// Each session uses 2 rows (title + output preview), Codex /ps style.
	const rowsPerSession = 2
	maxVisible := max(2, (frame.InnerH-6)/rowsPerSession)
	start, end := kit.VisibleWindow(m.cursor, len(m.sessions), maxVisible)
	if start > 0 || end < len(m.sessions) {
		fmt.Fprintf(&b, "%s\n\n", kit.PickerMutedStyle(th).Render(
			fmt.Sprintf("  %d–%d of %d", start+1, end, len(m.sessions))))
	}

	for i := start; i < end; i++ {
		b.WriteString(m.renderSession(th, m.sessions[i], i == m.cursor, frame.InnerW))
		b.WriteByte('\n')
	}

	b.WriteString("\n")
	b.WriteString(kit.PickerMutedStyle(th).Render(
		"↑↓ navigate  Space peek  Enter attach  x kill  r refresh  q close"))

	return kit.RenderStyledPickerOverlay(b.String(), m.width, m.height, kit.PickerBorderStyle(th))
}

// renderSession draws a Codex-style entry: primary title + recent output preview.
func (m PsModel) renderSession(th theme.Theme, s ShellItem, selected bool, innerW int) string {
	t := th
	statusStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(psStatusColor(th, s.Status)))
	nameStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Normal))
	metaStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
	if selected {
		nameStyle = nameStyle.Bold(true).Foreground(lipgloss.Color(t.Primary))
	}
	cursor := "  "
	if selected {
		cursor = "▶ "
	}

	elapsed := psElapsed(s)
	meta := s.Status
	if elapsed != "" {
		meta += " · " + elapsed
	}
	// Leave room for "▶ " + status/elapsed on the right.
	metaW := lipgloss.Width(meta) + 4
	titleBudget := max(16, innerW-metaW-4)
	title := kit.CompactPickerLine(ShellTitle(s, titleBudget), titleBudget)

	primary := fmt.Sprintf("%s%s  %s",
		cursor,
		nameStyle.Render(title),
		statusStyle.Render(meta),
	)

	preview := "(no output yet)"
	if lines := ShellRecentOutputLines(s, 1); len(lines) > 0 {
		preview = "… " + lines[0]
	}
	secondary := "    " + metaStyle.Render(kit.CompactPickerLine(preview, kit.PickerDescWidth(innerW)))
	return primary + "\n" + secondary
}
