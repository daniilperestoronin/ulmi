package chat

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/syntax"
)

type readCardLine struct {
	kind string // "code", "trunc", "plain"
	text string
}

const fileOpenHintText = "open in editor"

// renderReadCard renders file contents inside a bordered card with a header
// showing the filename.
func (m *ChatModel) renderReadCard(filename, content string, headerLine, msgIndex int, th theme.Theme) (string, FileOpenTarget) {
	displayName := diffDisplayPath(filename, m.cwd)
	if displayName == "" {
		displayName = "file"
	}

	cardWidth := m.cardWidth()
	innerWidth := m.cardInnerWidth(cardWidth)
	header, target := m.buildFileCardHeader(displayName, "", innerWidth, filename, 1, th)
	target.HeaderLine = headerLine

	maxLines := maxFullReadLines
	if m.toolOutputCompact && !m.expandedMsgs[msgIndex] {
		maxLines = maxCompactReadLines
	}
	lines := strings.Split(strings.TrimRight(content, "\n"), "\n")
	truncated := false
	if maxLines > 0 && len(lines) > maxLines {
		remaining := len(lines) - maxLines
		lines = lines[:maxLines]
		truncated = true
		lines = append(lines, fmt.Sprintf("… %d more lines", remaining))
	}

	body := renderReadCardBody(filename, lines, truncated, th)
	separator := cardSeparatorStyle(th).Render(strings.Repeat("─", innerWidth))
	card := cardBorderStyle(th).Width(cardWidth).Render(
		header + "\n" + separator + "\n" + strings.TrimRight(body, "\n"))
	if truncated || m.expandedMsgs[msgIndex] {
		m.registerExpandTarget(msgIndex, headerLine, card, m.expandedMsgs[msgIndex])
	}
	target = m.finalizeOpenTarget(card, headerLine, target)
	return card, target
}

// renderReadCardBody renders numbered read-tool lines with syntax highlighting.
func renderReadCardBody(filename string, lines []string, truncated bool, th theme.Theme) string {
	display := make([]readCardLine, 0, len(lines))
	codeParts := make([]string, 0, len(lines))
	codeSlots := make([]int, 0, len(lines))

	for _, line := range lines {
		if truncated && strings.HasPrefix(line, "…") {
			display = append(display, readCardLine{kind: "trunc", text: line})
			continue
		}
		if code, ok := parseNumberedReadLine(line); ok {
			slot := len(display)
			display = append(display, readCardLine{kind: "code"})
			codeSlots = append(codeSlots, slot)
			codeParts = append(codeParts, code)
			continue
		}
		display = append(display, readCardLine{kind: "plain", text: line})
	}

	if len(codeParts) > 0 {
		highlighted := syntax.Highlight(filename, strings.Join(codeParts, "\n"), th)
		hlLines := strings.Split(strings.TrimRight(highlighted, "\n"), "\n")
		if len(hlLines) == len(codeParts) {
			for i, slot := range codeSlots {
				display[slot].text = hlLines[i]
			}
		} else {
			for i, slot := range codeSlots {
				display[slot].text = cardContextLineStyle(th).Render(codeParts[i])
			}
		}
	}

	var sb strings.Builder
	for _, row := range display {
		switch row.kind {
		case "trunc":
			sb.WriteString(cardIconStyle(th).Render(row.text))
		case "plain":
			sb.WriteString(cardContextLineStyle(th).Render(row.text))
		case "code":
			sb.WriteString(row.text)
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

// parseNumberedReadLine splits "N|content" lines emitted by the read tool.
func parseNumberedReadLine(line string) (code string, ok bool) {
	idx := strings.Index(line, "|")
	if idx < 0 || idx >= 8 {
		return "", false
	}
	return line[idx+1:], true
}

// renderDiffCard renders a unified diff inside a bordered card with a header
// showing the filename and change counts.
func (m *ChatModel) renderDiffCard(filename, diff string, headerLine, msgIndex int, isError bool, th theme.Theme) (string, FileOpenTarget) {
	if filename == "" {
		filename = extractDiffPath(diff)
	}
	displayName := diffDisplayPath(filename, m.cwd)

	added, removed := countDiffChanges(diff)
	badge := formatChangeBadge(th, added, removed)

	cardWidth := m.cardWidth()
	innerWidth := m.cardInnerWidth(cardWidth)
	header, target := m.buildFileCardHeader(displayName, badge, innerWidth, filename, firstDiffLine(diff), th)
	target.HeaderLine = headerLine

	shown, hidden := m.truncateToolBody(diff, maxCompactDiffLines, msgIndex, isError)
	body := renderDiffLinesWithGutter(th, filename, shown, diffGutterWidth(diff), innerWidth)
	if hidden > 0 {
		body += "\n" + cardIconStyle(th).Render(fmt.Sprintf("… %d more lines", hidden))
	}

	separator := cardSeparatorStyle(th).Render(strings.Repeat("─", innerWidth))
	card := cardBorderStyle(th).Width(cardWidth).Render(
		header + "\n" + separator + "\n" + strings.TrimRight(body, "\n"))
	if hidden > 0 || m.expandedMsgs[msgIndex] {
		m.registerExpandTarget(msgIndex, headerLine, card, m.expandedMsgs[msgIndex])
	}
	target = m.finalizeOpenTarget(card, headerLine, target)
	return card, target
}

// diffDisplayPath returns a display-friendly path for a diff card header.
// When cwd is set it returns the path relative to cwd; otherwise it falls back
// to showing the immediate parent directory and the filename.
func diffDisplayPath(filename, cwd string) string {
	if filename == "" {
		return "diff"
	}
	if cwd != "" {
		if rel, err := filepath.Rel(cwd, filename); err == nil && !strings.HasPrefix(rel, "..") {
			return rel
		}
	}
	// Fallback: show parent directory + filename (e.g. "views/chat.go")
	parent := filepath.Base(filepath.Dir(filename))
	base := filepath.Base(filename)
	if parent == "." || parent == "" {
		return base
	}
	return parent + "/" + base
}

// renderSimpleResultCard renders a non-file tool result (write, patch, delete)
// as a concise bordered card.
func (m *ChatModel) renderSimpleResultCard(toolName, subject, body string, headerLine, msgIndex int, th theme.Theme) (string, FileOpenTarget) {
	name := filepath.Base(subject)
	if name == "." || name == "" {
		name = toolName
	}

	cardWidth := m.cardWidth()
	innerWidth := m.cardInnerWidth(cardWidth)
	header, target := m.buildFileCardHeader(name, "", innerWidth, subject, 1, th)
	target.HeaderLine = headerLine

	content := strings.TrimRight(body, "\n")
	if content == "" {
		content = subject
	}
	shown, hidden := m.truncateToolBody(content, maxCompactPreviewLines, msgIndex, false)
	if hidden > 0 {
		shown += "\n" + cardIconStyle(th).Render(fmt.Sprintf("… %d more lines", hidden))
	}

	card := cardBorderStyle(th).Width(cardWidth).Render(
		header + "\n" + chatToolResultStyle(th).Render(shown))
	if hidden > 0 || m.expandedMsgs[msgIndex] {
		m.registerExpandTarget(msgIndex, headerLine, card, m.expandedMsgs[msgIndex])
	}
	target = m.finalizeOpenTarget(card, headerLine, target)
	return card, target
}

// renderBashCard renders a bash tool result as a terminal-style bordered card
// with a shell indicator and the executed command in the header.
func (m *ChatModel) renderBashCard(command, body string, isError bool, headerLine, msgIndex int, th theme.Theme) string {
	shell := m.shellName
	if shell == "" {
		shell = "sh"
	}

	shellLabel := termHeaderStyle(th).Render(fmt.Sprintf("❯ %s", shell))
	cmd := command
	cardWidth := m.width - 4
	if cardWidth < 30 {
		cardWidth = 30
	}
	maxCmdLen := cardWidth - lipgloss.Width(shellLabel) - 6
	if maxCmdLen > 0 && len(cmd) > maxCmdLen {
		cmd = cmd[:maxCmdLen-3] + "..."
	}
	header := fmt.Sprintf("%s  %s", shellLabel, termCommandStyle(th).Render(cmd))

	shown, hidden := m.truncateToolBody(body, maxCompactPreviewLines, msgIndex, isError)

	border := cardBorderStyle(th)
	if isError {
		border = cardErrorBorderStyle(th)
	}

	var sb strings.Builder
	sb.WriteString(header)
	sb.WriteString("\n")
	if shown != "" {
		sb.WriteString(shown)
		sb.WriteString("\n")
	}
	if hidden > 0 {
		sb.WriteString(cardIconStyle(th).Render(fmt.Sprintf("… %d more lines", hidden)))
		sb.WriteString("\n")
	}

	if isError {
		sb.WriteString(termExitErrStyle(th).Render("✕ error"))
	} else {
		sb.WriteString(termExitOKStyle(th).Render("exit: 0"))
	}

	card := border.Width(cardWidth).Render(sb.String())
	if hidden > 0 || m.expandedMsgs[msgIndex] {
		m.registerExpandTarget(msgIndex, headerLine, card, m.expandedMsgs[msgIndex])
	}
	return card
}

// renderErrorCard renders a tool error inside a bordered card with an error-colored
// border, showing the filename (or tool subject) in the header.
func (m *ChatModel) renderErrorCard(subject, body string, th theme.Theme) string {
	name := filepath.Base(subject)
	if name == "." || name == "" {
		name = "error"
	}

	header := fmt.Sprintf("%s %s",
		chatToolErrorStyle(th).Render("✕"),
		cardFilenameStyle(th).Render(name))

	content := strings.TrimRight(body, "\n")
	if content == "" {
		content = subject
	}

	cardWidth := m.width - 4
	if cardWidth < 20 {
		cardWidth = 20
	}

	return cardErrorBorderStyle(th).Width(cardWidth).Render(
		header + "\n" + chatToolErrorStyle(th).Render(content))
}

func (m *ChatModel) cardWidth() int {
	cardWidth := m.width - 4
	if cardWidth < 20 {
		return 20
	}
	return cardWidth
}

func (m *ChatModel) cardInnerWidth(cardWidth int) int {
	innerWidth := cardWidth - 4
	if innerWidth < 1 {
		return 1
	}
	return innerWidth
}

func (m *ChatModel) buildFileCardHeader(displayName, badge string, innerWidth int, filename string, line int, th theme.Theme) (string, FileOpenTarget) {
	left := fmt.Sprintf("%s %s",
		cardIconStyle(th).Render("◎"),
		cardFilenameStyle(th).Render(displayName))
	if badge != "" {
		left += " " + badge
	}

	hint := cardOpenHintStyle(th).Render(fileOpenHintText)
	leftWidth := lipgloss.Width(left)
	hintWidth := lipgloss.Width(hint)
	pad := innerWidth - leftWidth - hintWidth
	if pad < 1 {
		pad = 1
	}

	header := left + strings.Repeat(" ", pad) + hint
	target := FileOpenTarget{
		Path: m.absPath(filename),
		Line: line,
	}
	return header, target
}

// finalizeOpenTarget locates the rendered card row that contains the
// "open in editor" hint.  HeaderLine must refer to that row in the final
// viewport content, not the card's top border row.
func (m *ChatModel) finalizeOpenTarget(card string, cardStartLine int, target FileOpenTarget) FileOpenTarget {
	for i, ln := range strings.Split(card, "\n") {
		if !strings.Contains(ansi.Strip(ln), fileOpenHintText) {
			continue
		}
		target.HeaderLine = cardStartLine + i
		if start, end, ok := hintColumns(ln); ok {
			target.HintStart = start
			target.HintEnd = end
		}
		break
	}
	return target
}
