package ops

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// View renders the permissions overlay.
func (m PermissionsModel) View(th theme.Theme) string {
	t := th
	title := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(t.Primary)).Render("Permissions")
	hint := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted)).Render(
		"↑↓ navigate  ←→ cycle  a add rule  x delete  enter/p persist  esc apply & close",
	)
	section := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted)).Render

	rows := make([]string, 0, m.rowCount()+2)
	rows = append(rows,
		fmt.Sprintf("Preset          %s", m.preset),
		fmt.Sprintf("edit (category) %s", displayLevel(m.cfg.Edit)),
		fmt.Sprintf("bash (category) %s", displayLevel(m.cfg.Bash)),
	)
	for _, name := range m.toolNames {
		rows = append(rows, fmt.Sprintf("%-16s %s", name, displayLevel(m.cfg.Tools[name])))
	}
	for _, rule := range m.cfg.Rules {
		rows = append(rows, fmt.Sprintf("Rule     %s  edit=%s bash=%s",
			rule.Pattern, displayLevel(rule.Edit), displayLevel(rule.Bash)))
	}
	rows = append(rows, "Persist to ~/.config/ulmi/config.yaml", "Done")

	var b strings.Builder
	b.WriteString(title)
	b.WriteString("\n\n")
	sel := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Primary)).Bold(true)
	normal := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Normal))

	writeRow := func(i int, row string) {
		prefix := "  "
		style := normal
		if i == m.cursor {
			prefix = "▸ "
			style = sel
		}
		b.WriteString(style.Render(prefix + row))
		b.WriteString("\n")
	}

	// Preset + categories.
	for i := 0; i < permRowFirstTool; i++ {
		writeRow(i, rows[i])
	}
	b.WriteString(section("  ── tools ──"))
	b.WriteString("\n")
	for i := permRowFirstTool; i < m.toolsEnd(); i++ {
		writeRow(i, rows[i])
	}
	b.WriteString(section("  ── rules ──"))
	b.WriteString("\n")
	for i := m.rulesStart(); i < m.rowCount(); i++ {
		writeRow(i, rows[i])
	}

	b.WriteString("\n")
	b.WriteString(hint)
	if m.status != "" {
		b.WriteString("\n")
		b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(t.Info)).Render(m.status))
	}

	boxW := m.width - 8
	if boxW < 40 {
		boxW = 40
	}
	if boxW > 72 {
		boxW = 72
	}
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(t.Primary)).
		Padding(1, 2).
		Width(boxW).
		Render(b.String())
}
