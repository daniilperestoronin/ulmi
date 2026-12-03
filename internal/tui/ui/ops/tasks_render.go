package ops

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/glamour"
	styles "github.com/charmbracelet/glamour/styles"
	"github.com/charmbracelet/x/ansi"
	"github.com/lucasb-eyer/go-colorful"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// buildAttachDocument builds the full scrollable attach body: transcript +
// final result/error, with markdown for assistant text (Claude/Codex-style).
func buildAttachDocument(th theme.Theme, j TaskItem, width int) []string {
	var lines []string
	lastAssistant := ""
	for _, e := range j.Transcript {
		if e.Kind == TaskEntryAssistant {
			lastAssistant = e.Text
		}
		lines = append(lines, renderAttachEntry(th, e, width)...)
	}

	muted := kit.PickerMutedStyle(th)
	if j.Status != TaskRunning && j.Result != "" && strings.TrimSpace(j.Result) != strings.TrimSpace(lastAssistant) {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, muted.Render("─── Result ───"))
		lines = append(lines, renderMarkdownBlock(th, j.Result, width)...)
	}
	if j.Error != "" {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		errStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(th.Error))
		lines = append(lines, muted.Render("─── Error ───"))
		for _, line := range wrapPlainBlock(j.Error, width) {
			lines = append(lines, errStyle.Render(line))
		}
	}
	if len(lines) == 0 {
		return []string{muted.Render("(no live output yet)")}
	}
	return lines
}
func renderAttachWindow(th theme.Theme, lines []string, maxLines, scroll int) string {
	if len(lines) == 0 {
		return kit.PickerMutedStyle(th).Render("(no live output yet)")
	}
	if scroll > 0 {
		if scroll >= len(lines) {
			scroll = len(lines) - 1
		}
		lines = lines[scroll:]
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	return strings.Join(lines, "\n")
}
func renderAttachEntry(th theme.Theme, e TaskTranscriptEntry, width int) []string {
	t := th
	switch e.Kind {
	case TaskEntryUser:
		style := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Primary))
		var out []string
		for i, line := range wrapPlainBlock(e.Text, width-2) {
			prefix := "> "
			if i > 0 {
				prefix = "  "
			}
			out = append(out, style.Render(prefix+line))
		}
		return out
	case TaskEntryAssistant:
		return renderMarkdownBlock(th, e.Text, width)
	case TaskEntryToolInvoke:
		style := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
		return []string{style.Render(kit.CompactPickerLine("⚒ "+e.Text, width))}
	case TaskEntryToolResult:
		style := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Success))
		if e.IsError || strings.HasPrefix(e.Text, "⚠") {
			style = lipgloss.NewStyle().Foreground(lipgloss.Color(t.Warning))
		}
		header := kit.CompactPickerLine(e.Text, width)
		if e.Body == "" {
			return []string{style.Render(header)}
		}
		out := []string{style.Render(header)}
		bodyLines := wrapPlainBlock(e.Body, width)
		const maxAttachBodyLines = 40
		if len(bodyLines) > maxAttachBodyLines {
			hidden := len(bodyLines) - maxAttachBodyLines
			bodyLines = bodyLines[:maxAttachBodyLines]
			bodyLines = append(bodyLines, kit.PickerMutedStyle(th).Render(
				fmt.Sprintf("… %d more lines (open Session view / expand)", hidden)))
		}
		for _, line := range bodyLines {
			out = append(out, style.Render(line))
		}
		return out
	case TaskEntryProgress:
		style := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
		return []string{style.Render(kit.CompactPickerLine("… "+e.Text, width))}
	default:
		return wrapPlainBlock(e.Text, width)
	}
}
func renderTaskTranscript(th theme.Theme, entries []TaskTranscriptEntry, width, maxLines, scroll int) string {
	// Peek keeps a compact one-line-per-entry preview.
	lines := transcriptDisplayLines(entries)
	if len(lines) == 0 {
		return kit.PickerMutedStyle(th).Render("  (no live output yet)")
	}
	if scroll > 0 {
		if scroll >= len(lines) {
			scroll = len(lines) - 1
		}
		lines = lines[scroll:]
	}
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	bodyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(th.Normal))
	var b strings.Builder
	for _, line := range lines {
		b.WriteString(bodyStyle.Render(kit.CompactPickerLine(line, kit.PickerDescWidth(width))))
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}
func renderMarkdownBlock(th theme.Theme, md string, width int) []string {
	md = strings.TrimSpace(md)
	if md == "" {
		return nil
	}
	if width < 20 {
		width = 20
	}
	r, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle(glamourStyleName(th)),
		glamour.WithWordWrap(width),
	)
	if err != nil {
		return stylePlainBlock(th, md, width)
	}
	out, err := r.Render(md)
	if err != nil {
		return stylePlainBlock(th, md, width)
	}
	out = strings.TrimRight(out, "\n")
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}
func stylePlainBlock(th theme.Theme, s string, width int) []string {
	style := lipgloss.NewStyle().Foreground(lipgloss.Color(th.Normal))
	var out []string
	for _, line := range wrapPlainBlock(s, width) {
		out = append(out, style.Render(line))
	}
	return out
}
func wrapPlainBlock(s string, width int) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	if strings.TrimSpace(s) == "" {
		return nil
	}
	if width < 8 {
		width = 8
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		if para == "" {
			out = append(out, "")
			continue
		}
		wrapped := ansi.Wrap(para, width, "")
		out = append(out, strings.Split(wrapped, "\n")...)
	}
	return out
}
func transcriptDisplayLines(entries []TaskTranscriptEntry) []string {
	return TaskDisplayLines(entries)
}
func taskShortID(id string) string {
	if len(id) >= 8 {
		return id[:8]
	}
	return id
}

func glamourStyleName(th theme.Theme) string {
	c, err := colorful.Hex(th.Background)
	if err != nil {
		return styles.DarkStyle
	}
	_, _, l := c.Hsl()
	if l < 0.5 {
		return styles.DarkStyle
	}
	return styles.LightStyle
}
