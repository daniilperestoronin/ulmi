package chat

import (
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

const maxThinkingLines = 50

// Compact preview limits for tool result bodies (view-only truncation).
const (
	maxCompactPreviewLines = 5
	maxCompactReadLines    = 10
	maxCompactDiffLines    = 12
	maxFullReadLines       = 200 // soft cap even in full mode
)

func (m *ChatModel) renderMessage(msg ChatMsg, streaming bool, th theme.Theme) (label, content string) {
	switch msg.Role {
	case "user":
		label = chatUserLabel(th).Render("  You")
		content = chatMsgStyle().Render(msg.Content)
	default: // assistant
		label = chatAssistantLabel(th).Render("  Assistant")
		var parts []string

		thinkingActive := msg.Thinking != ""
		if thinkingActive {
			parts = append(parts, m.renderThinkingCard(msg.Thinking, streaming && msg.Content == "", th))
		}

		switch {
		case streaming && msg.Content == "" && !thinkingActive:
			parts = append(parts, chatSpinnerStyle(th).Render(m.spinnerFrame+"  waiting…"))
		case msg.Content != "":
			rendered, err := m.renderMarkdown(msg.Content)
			if err != nil {
				rendered = msg.Content
			}
			parts = append(parts, rendered)
			if streaming {
				parts = append(parts, chatSpinnerStyle(th).Render(m.spinnerFrame))
			}
		}

		if !streaming && msg.UsageLine != "" {
			parts = append(parts, chatUsageStyle(th).Render("  "+msg.UsageLine))
		}

		content = strings.Join(parts, "\n")
	}
	return label, content
}

// renderThinkingCard renders reasoning content inside a bordered card,
// showing only the last maxThinkingLines to keep the viewport manageable.
func (m *ChatModel) renderThinkingCard(thinking string, streaming bool, th theme.Theme) string {
	text := strings.TrimSpace(thinking)
	lines := strings.Split(text, "\n")

	truncated := false
	if len(lines) > maxThinkingLines {
		lines = lines[len(lines)-maxThinkingLines:]
		truncated = true
	}

	var body strings.Builder
	if truncated {
		body.WriteString(chatThinkingBodyStyle(th).Render(
			fmt.Sprintf("  … %d lines above …", len(strings.Split(text, "\n"))-maxThinkingLines)))
		body.WriteString("\n")
	}
	for _, ln := range lines {
		body.WriteString(chatThinkingBodyStyle(th).Render("  " + ln))
		body.WriteString("\n")
	}
	if streaming {
		body.WriteString(chatSpinnerStyle(th).Render(m.spinnerFrame))
	}

	header := chatThinkingHeaderStyle(th).Render("💭 Thinking")
	cardWidth := m.width - chatContentIndent - 4
	if cardWidth < 40 {
		cardWidth = 40
	}
	separator := cardSeparatorStyle(th).Render(strings.Repeat("─", cardWidth-2))

	return chatThinkingBorderStyle(th).Width(cardWidth).Render(
		header + "\n" + separator + "\n" + strings.TrimRight(body.String(), "\n"))
}

// renderToolContent renders tool call invocations, diff output, and plain results
// with distinct visual styles. File reads and edits are rendered as bordered
// cards similar to modern code-review UIs.
func (m *ChatModel) renderToolContent(msg ChatMsg, line *int, showProgress bool, msgIndex int, th theme.Theme) string {
	text := msg.Content
	if IsTaskStatusMessage(text) {
		return m.renderTaskToolMessage(msg, showProgress, th)
	}

	if strings.HasPrefix(text, "⚒ ") {
		out := chatToolCallStyle(th).Render(text)
		if showProgress {
			progress := m.toolProgress
			if progress == "" {
				progress = "running…"
			}
			out += "\n" + chatSpinnerStyle(th).Render(m.spinnerFrame+"  "+progress)
		}
		return out
	}

	if strings.HasPrefix(text, "✓ ") || strings.HasPrefix(text, "⚠ ") {
		return m.renderToolResult(text, line, msgIndex, th)
	}

	if isDiffContent(text) {
		out, target := m.renderDiffCard("", text, *line, msgIndex, false, th)
		m.registerOpenTarget(target)
		return out
	}

	return chatMsgStyle().Render(text)
}

// renderTaskToolMessage renders a task invoke / frozen task status card, with
// optional in-place live rows while sub-agents are still running.
func (m *ChatModel) renderTaskToolMessage(msg ChatMsg, showProgress bool, th theme.Theme) string {
	text := msg.Content
	var out string
	switch {
	case strings.HasPrefix(text, "⚒ "), strings.HasPrefix(text, "▶ "):
		out = chatToolCallStyle(th).Render(firstLine(text))
	case strings.HasPrefix(text, "⚠ "):
		out = chatToolErrorStyle(th).Render(text)
	default:
		out = chatToolResultStyle(th).Render(text)
	}
	if showProgress && len(msg.LiveJobs) == 0 {
		progress := m.toolProgress
		if progress == "" {
			progress = "running…"
		}
		out += "\n" + chatSpinnerStyle(th).Render(m.spinnerFrame+"  "+progress)
	}
	if live := m.renderMessageLiveJobs(msg, th); live != "" {
		out += "\n" + live
	}
	return out
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// renderToolResult dispatches success/error tool results to the appropriate
// card renderer based on tool name.
func (m *ChatModel) renderToolResult(text string, line *int, msgIndex int, th theme.Theme) string {
	isError := strings.HasPrefix(text, "⚠ ")
	toolName, subject, body := parseToolResultHeader(text)

	switch toolName {
	case "read":
		if isError {
			return m.renderErrorCard(subject, body, th)
		}
		out, target := m.renderReadCard(subject, body, *line, msgIndex, th)
		m.registerOpenTarget(target)
		return out
	case "edit":
		if isError {
			return m.renderErrorCard(subject, body, th)
		}
		path := subject
		if path == "" {
			path = extractDiffPath(body)
		}
		out, target := m.renderDiffCard(path, body, *line, msgIndex, false, th)
		m.registerOpenTarget(target)
		return out
	case "write", "patch", "delete":
		if isError {
			return m.renderErrorCard(subject, body, th)
		}
		out, target := m.renderSimpleResultCard(toolName, subject, body, *line, msgIndex, th)
		m.registerOpenTarget(target)
		return out
	case "bash":
		return m.renderBashCard(subject, body, isError, *line, msgIndex, th)
	case "todo_write", "todo_read":
		return m.renderTodoCard(th, body, isError)
	}

	if isError {
		return chatToolErrorStyle(th).Render(text)
	}
	shown, hidden := m.truncateToolBody(body, maxCompactPreviewLines, msgIndex, false)
	if hidden > 0 {
		shown += "\n" + cardIconStyle(th).Render(fmt.Sprintf("… %d more lines", hidden))
		m.registerExpandTarget(msgIndex, *line, shown, false)
	}
	return chatToolResultStyle(th).Render(prefixToolResult(toolName, subject, shown, false))
}

func prefixToolResult(toolName, subject, body string, isError bool) string {
	mark := "✓"
	if isError {
		mark = "⚠"
	}
	header := mark + " " + toolName
	if subject != "" {
		header += ": " + subject
	}
	if body == "" {
		return header
	}
	return header + "\n" + body
}

// bodyExpanded reports whether a tool body should render in full.
func (m *ChatModel) bodyExpanded(msgIndex int, isError bool) bool {
	if isError {
		return true
	}
	if m.expandedMsgs[msgIndex] {
		return true
	}
	return !m.toolOutputCompact
}

// truncateToolBody returns a line-capped preview and the number of hidden lines.
// When expanded (or limit <= 0), the full body is returned with hidden == 0.
func (m *ChatModel) truncateToolBody(body string, limit int, msgIndex int, isError bool) (shown string, hidden int) {
	trimmed := strings.TrimRight(body, "\n")
	if trimmed == "" {
		return "", 0
	}
	if m.bodyExpanded(msgIndex, isError) || limit <= 0 {
		return trimmed, 0
	}
	lines := strings.Split(trimmed, "\n")
	if len(lines) <= limit {
		return trimmed, 0
	}
	return strings.Join(lines[:limit], "\n"), len(lines) - limit
}

func (m *ChatModel) registerExpandTarget(msgIndex, startLine int, card string, expanded bool) {
	endLine := startLine + strings.Count(card, "\n") + 1
	m.expandTargets = append(m.expandTargets, ToolExpandTarget{
		MsgIndex:  msgIndex,
		StartLine: startLine,
		EndLine:   endLine,
		Expanded:  expanded,
	})
}

func (m *ChatModel) renderMarkdown(md string) (string, error) {
	if m.renderer == nil || strings.TrimSpace(md) == "" {
		return md, nil
	}
	// Single-entry memo: the streaming message re-renders every frame, but its
	// content only changes on a new token — spinner ticks reuse the last render
	// instead of re-parsing markdown. The memo is reset whenever the renderer or
	// theme changes (resetRenderCaches).
	if md == m.mdMemoKey {
		return m.mdMemoVal, nil
	}
	out, err := m.renderer.Render(md)
	if err != nil {
		return md, fmt.Errorf("render markdown: %w", err)
	}
	m.mdMemoKey = md
	m.mdMemoVal = out
	return out, nil
}
