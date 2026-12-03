package ops

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// View renders the MCP overlay.
func (m MCPModel) View(th theme.Theme) string {
	switch m.mode {
	case mcpModeDetail:
		return m.viewDetail(th)
	default:
		return m.viewList(th)
	}
}
func (m MCPModel) viewList(th theme.Theme) string {
	t := th
	frame := kit.ComputePickerFrame(m.width, m.height)

	var b strings.Builder
	b.WriteString(kit.PickerPanelTitle(th, "MCP Servers"))
	b.WriteString("\n\n")

	if len(m.states) == 0 {
		mutedStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
		b.WriteString(mutedStyle.Render("No MCP servers configured."))
		b.WriteString("\n\n")
		b.WriteString(mutedStyle.Render("Add a server with: ulmi mcp add"))
	} else {
		maxVisible := max(4, (frame.InnerH-6)/2)
		start, end := kit.VisibleWindow(m.cursor, len(m.states), maxVisible)
		if start > 0 || end < len(m.states) {
			rangeStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
			fmt.Fprintf(&b, "%s\n\n", rangeStyle.Render(fmt.Sprintf("  %d–%d of %d", start+1, end, len(m.states))))
		}
		for i := start; i < end; i++ {
			s := m.states[i]
			line := m.renderServerLine(th, s, i == m.cursor)
			b.WriteString(line)
			b.WriteString("\n")
			if s.Status == MCPError && s.Error != "" {
				errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Error)).PaddingLeft(4)
				b.WriteString(errStyle.Render("└─ " + kit.CompactPickerLine(s.Error, kit.PickerDescWidth(frame.InnerW))))
				b.WriteString("\n")
			}
		}
	}

	b.WriteString("\n")
	hintsStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
	b.WriteString(hintsStyle.Render("↑↓ navigate  Enter detail  r reconnect  d disable/enable  q close"))

	return kit.RenderStyledPickerOverlay(b.String(), m.width, m.height, kit.PickerBorderStyle(th))
}
func (m MCPModel) renderServerLine(th theme.Theme, s MCPServerItem, selected bool) string {
	t := th

	var indicator string
	var statusColor string
	switch s.Status {
	case MCPConnected:
		indicator = "✓"
		statusColor = t.Success
	case MCPError:
		indicator = "✗"
		statusColor = t.Error
	case MCPDisabled:
		indicator = "○"
		statusColor = t.Muted
	case MCPDisconnected:
		indicator = "—"
		statusColor = t.Warning
	case MCPConnecting:
		indicator = "…"
		statusColor = t.Warning
	}

	indStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(statusColor))
	nameStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Normal))
	statusStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))

	if selected {
		nameStyle = nameStyle.Bold(true).Foreground(lipgloss.Color(t.Primary))
	}

	toolCount := "—"
	if len(s.Tools) > 0 {
		toolCount = fmt.Sprintf("%d tools", len(s.Tools))
	}

	cursor := "  "
	if selected {
		cursor = "▶ "
	}

	name := kit.CompactPickerLine(s.Name, 24)
	return fmt.Sprintf("%s%s %s  %s  %s",
		cursor,
		indStyle.Render(indicator),
		nameStyle.Render(padRight(name, 24)),
		statusStyle.Render(padRight(s.Status, 14)),
		statusStyle.Render(toolCount),
	)
}
func (m MCPModel) viewDetail(th theme.Theme) string {
	t := th
	frame := kit.ComputePickerFrame(m.width, m.height)

	s := m.selectedState()
	if s == nil {
		return kit.PickerEmptyPanel(th, "MCP Servers", "No server selected.", "q close", m.width, m.height)
	}

	var b strings.Builder
	b.WriteString(kit.PickerPanelTitle(th, s.Name))
	b.WriteString("\n\n")
	m.writeMCPDetailMeta(&b, th, frame.InnerW, s)
	m.writeMCPDetailTools(&b, th, frame, s)

	b.WriteString("\n")
	hintsStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
	b.WriteString(hintsStyle.Render("↑↓ navigate  Space toggle tool  r reconnect  d disable/enable  Esc back"))

	return kit.RenderStyledPickerOverlay(b.String(), m.width, m.height, kit.PickerBorderStyle(th))
}

func (m MCPModel) writeMCPDetailMeta(b *strings.Builder, th theme.Theme, innerW int, s *MCPServerItem) {
	t := th
	labelStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted)).Width(14)
	valStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Normal))

	b.WriteString(labelStyle.Render("Status:") + mcpStatusIndicator(th, s.Status, valStyle) + "\n")
	b.WriteString(labelStyle.Render("Tools:") + valStyle.Render(strconv.Itoa(len(s.Tools))) + "\n")
	if s.ResourceCount > 0 {
		b.WriteString(labelStyle.Render("Resources:") + valStyle.Render(strconv.Itoa(s.ResourceCount)) + "\n")
	}
	if s.PromptCount > 0 {
		b.WriteString(labelStyle.Render("Prompts:") + valStyle.Render(strconv.Itoa(s.PromptCount)) + "\n")
	}
	if !s.ConnectedAt.IsZero() {
		b.WriteString(labelStyle.Render("Connected:") + valStyle.Render(relativeAge(s.ConnectedAt)) + "\n")
	}
	if s.Error != "" {
		errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Error))
		b.WriteString(labelStyle.Render("Error:") + errStyle.Render(kit.CompactPickerLine(s.Error, kit.PickerDescWidth(innerW))) + "\n")
	}
}

func mcpStatusIndicator(th theme.Theme, status string, valStyle lipgloss.Style) string {
	t := th
	switch status {
	case MCPConnected:
		return lipgloss.NewStyle().Foreground(lipgloss.Color(t.Success)).Render("✓ connected")
	case MCPError:
		return lipgloss.NewStyle().Foreground(lipgloss.Color(t.Error)).Render("✗ error")
	case MCPDisabled:
		return lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted)).Render("○ disabled")
	case MCPDisconnected:
		return lipgloss.NewStyle().Foreground(lipgloss.Color(t.Warning)).Render("— disconnected")
	default:
		return valStyle.Render(status)
	}
}

func (m MCPModel) writeMCPDetailTools(b *strings.Builder, th theme.Theme, frame kit.PickerFrame, s *MCPServerItem) {
	if len(s.Tools) == 0 {
		return
	}
	t := th
	b.WriteString("\n")
	sectionStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(t.Normal))
	b.WriteString(sectionStyle.Render("─── Tools ───"))
	b.WriteString("\n")

	maxVisible := max(4, frame.InnerH/3)
	start, end := kit.VisibleWindow(m.toolCursor, len(s.Tools), maxVisible)
	if start > 0 || end < len(s.Tools) {
		rangeStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
		fmt.Fprintf(b, "%s\n", rangeStyle.Render(fmt.Sprintf("  %d–%d of %d", start+1, end, len(s.Tools))))
	}

	for i := start; i < end; i++ {
		tool := s.Tools[i]
		cursor := "  "
		toolNameStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Normal))
		descStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
		if i == m.toolCursor {
			cursor = "▶ "
			toolNameStyle = toolNameStyle.Bold(true).Foreground(lipgloss.Color(t.Primary))
		}

		key := s.Name + ":" + tool.Name
		toggle := "[✓]"
		toggleStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Success))
		if m.disabledTools[key] {
			toggle = "[ ]"
			toggleStyle = toggleStyle.Foreground(lipgloss.Color(t.Muted))
		}

		desc := kit.CompactPickerLine(tool.Description, kit.PickerDescWidth(frame.InnerW)-30)
		fmt.Fprintf(b, "%s%s %s  %s\n",
			cursor,
			toggleStyle.Render(toggle),
			toolNameStyle.Render(padRight(tool.Name, 24)),
			descStyle.Render(desc),
		)
	}
}

func padRight(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + strings.Repeat(" ", n-len(s))
}
func relativeAge(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}
