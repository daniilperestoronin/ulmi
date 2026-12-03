package chat

// Chat block cache, viewport content assembly, and the exit transcript.

import (
	"slices"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// renderedBlock is a message's rendered output plus its interactive targets,
// with target line offsets relative to the block's first line so blocks can be
// cached and re-stitched at any absolute position.
type renderedBlock struct {
	body          string
	lineCount     int
	openTargets   []FileOpenTarget
	expandTargets []ToolExpandTarget
}

// resetRenderCaches drops all cached blocks and the markdown memo. Call after a
// change that affects how every message renders (width, theme, compact mode).
func (m *ChatModel) resetRenderCaches() {
	m.blockCache = nil
	m.mdMemoKey = ""
	m.mdMemoVal = ""
}

// invalidateBlock marks a single message dirty so it re-renders next build.
func (m *ChatModel) invalidateBlock(i int) {
	if i >= 0 && i < len(m.blockCache) {
		m.blockCache[i] = nil
	}
}

// trimBlockCache keeps blockCache from outliving the messages it mirrors.
func (m *ChatModel) trimBlockCache() {
	if len(m.blockCache) > len(m.messages) {
		m.blockCache = m.blockCache[:len(m.messages)]
	}
}

func (m *ChatModel) cachedBlock(i int) *renderedBlock {
	if i >= 0 && i < len(m.blockCache) {
		return m.blockCache[i]
	}
	return nil
}

func (m *ChatModel) storeBlock(i int, b renderedBlock) {
	for len(m.blockCache) <= i {
		m.blockCache = append(m.blockCache, nil)
	}
	m.blockCache[i] = &b
}

// refreshContentFollowBottom re-renders messages and scrolls to the bottom
// only when the viewport was already at the bottom (auto-follow mode).
func (m *ChatModel) refreshContentFollowBottom() {
	atBottom := m.vp.AtBottom()
	m.refreshContent(m.paintTheme())
	if atBottom {
		m.vp.GotoBottom()
	}
}

// refreshContent re-renders all messages into the viewport.
func (m *ChatModel) refreshContent(th theme.Theme) {
	m.cacheTheme = th.Name
	m.openTargets = nil
	m.expandTargets = nil
	m.contentLines = nil

	if len(m.messages) == 0 {
		m.vp.SetContent(m.emptyStateView(th))
		return
	}

	content := m.buildContent(contentBuildOpts{
		includeConfirm: true,
		streaming:      true,
		toolProgress:   true,
	}, th)
	m.contentLines = strings.Split(content, "\n")
	m.vp.SetContent(content)
}

// emptyStateView returns the centered splash logo shown when the chat has no
// messages yet (Vim-style horizontal and vertical centering).
func (m *ChatModel) emptyStateView(th theme.Theme) string {
	const logo = `╻ ╻╻  ┏┳┓╻
┃ ┃┃  ┃┃┃┃
┗━┛┗━╸╹ ╹╹`
	content := dimPlainStyle(th).Render(lipgloss.JoinVertical(lipgloss.Center,
		logo, "", "terminal AI agent", "", "Start a conversation by typing below…"))
	w, h := m.width, m.height
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, content)
}

// contentBuildOpts controls what buildContent includes beyond message bodies.
type contentBuildOpts struct {
	includeConfirm bool // inline permission confirm below messages
	streaming      bool // show spinner on the last message while spinning
	toolProgress   bool // show live progress on the active tool call
}

// buildContent renders all chat messages into a single string using the same
// cards/markdown path as the in-session viewport. Static messages are served
// from blockCache; only the streaming message and an active tool-progress line
// are re-rendered, keeping per-frame cost independent of transcript length.
func (m *ChatModel) buildContent(opts contentBuildOpts, th theme.Theme) string {
	last := len(m.messages) - 1
	lastToolIdx := lastToolCallIndex(m.messages)

	var sb strings.Builder
	line := 0
	for i, msg := range m.messages {
		if i > 0 && (msg.Role == "assistant" || msg.Role == "user") {
			sb.WriteString("\n")
			advanceContentLines(&line, "\n")
		}

		streaming := opts.streaming && m.spinning && i == last
		showProgress := opts.toolProgress && m.toolRunning && i == lastToolIdx
		hasLive := len(msg.LiveJobs) > 0
		dynamic := streaming || showProgress || hasLive

		block := m.blockFor(i, msg, streaming, showProgress, dynamic, th)
		m.appendBlockTargets(block, line)
		sb.WriteString(block.body)
		line += block.lineCount
	}
	if opts.includeConfirm && m.inlineConfirm != "" {
		sb.WriteString("\n")
		advanceContentLines(&line, "\n")
		sb.WriteString(m.inlineConfirm)
		sb.WriteString("\n")
		advanceContentLines(&line, m.inlineConfirm+"\n")
	}
	return sb.String()
}

// lastToolCallIndex returns the index of the most recent "⚒ " tool-call
// message, or -1 when there is none. That message hosts the live progress line.
func lastToolCallIndex(messages []ChatMsg) int {
	idx := -1
	for i, msg := range messages {
		if msg.Role == "tool" && strings.HasPrefix(msg.Content, "⚒ ") {
			idx = i
		}
	}
	return idx
}

// blockFor returns message i's rendered block, from cache when the message is
// static, or freshly rendered when it is dynamic (streaming / showing progress).
func (m *ChatModel) blockFor(i int, msg ChatMsg, streaming, showProgress, dynamic bool, th theme.Theme) renderedBlock {
	if !dynamic {
		if b := m.cachedBlock(i); b != nil {
			return *b
		}
	}
	b := m.renderBlockUncached(i, msg, streaming, showProgress, th)
	if !dynamic {
		m.storeBlock(i, b)
	}
	return b
}

// renderBlockUncached renders a single message into a self-contained block whose
// target offsets are relative to the block's first line. The rendering path is
// identical to the previous inline body assembly so output stays byte-for-byte
// the same; only the bookkeeping (local line counter, captured targets) differs.
func (m *ChatModel) renderBlockUncached(i int, msg ChatMsg, streaming, showProgress bool, th theme.Theme) renderedBlock {
	openStart := len(m.openTargets)
	expandStart := len(m.expandTargets)

	var sb strings.Builder
	local := 0
	var content string
	switch msg.Role {
	case "tool":
		content = m.renderToolContent(msg, &local, showProgress, i, th)
	default:
		label, body := m.renderMessage(msg, streaming, th)
		sb.WriteString(label)
		sb.WriteString("\n")
		advanceContentLines(&local, label+"\n")
		content = body
	}
	sb.WriteString(content)
	if !strings.HasSuffix(content, "\n") {
		sb.WriteString("\n")
	}
	advanceContentLines(&local, content)

	// Card renderers register targets on the model with block-relative offsets
	// (headerLine started at 0). Detach them into the block and rewind the model
	// slices; buildContent re-adds them at the block's absolute position.
	open := slices.Clone(m.openTargets[openStart:])
	expand := slices.Clone(m.expandTargets[expandStart:])
	m.openTargets = m.openTargets[:openStart]
	m.expandTargets = m.expandTargets[:expandStart]

	return renderedBlock{
		body:          sb.String(),
		lineCount:     local,
		openTargets:   open,
		expandTargets: expand,
	}
}

// appendBlockTargets adds a block's interactive targets to the model, shifting
// their line offsets by the block's absolute start line.
func (m *ChatModel) appendBlockTargets(b renderedBlock, offset int) {
	for _, t := range b.openTargets {
		t.HeaderLine += offset
		m.openTargets = append(m.openTargets, t)
	}
	for _, t := range b.expandTargets {
		t.StartLine += offset
		t.EndLine += offset
		m.expandTargets = append(m.expandTargets, t)
	}
}

// ExitTranscript returns the full chat as rendered for the viewport (same
// cards/markdown/ANSI as in-session), without spinner or inline confirm.
// Empty chat returns "".
func (m ChatModel) ExitTranscript() string {
	if len(m.messages) == 0 {
		return ""
	}
	cm := m
	if cm.width <= 0 {
		cm.width = 80
	}
	// cm shares the live model's backing slices; give it independent render
	// state so building the transcript cannot corrupt the live caches/targets.
	cm.openTargets = nil
	cm.expandTargets = nil
	cm.blockCache = nil
	cm.mdMemoKey = ""
	cm.mdMemoVal = ""
	cm.initRenderer(cm.paintTheme())
	return cm.buildContent(contentBuildOpts{}, cm.paintTheme())
}
