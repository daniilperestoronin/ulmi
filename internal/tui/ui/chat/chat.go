// Package chat is the scrollable transcript, tool cards, and live sub-agent rows.
package chat

import (
	"slices"
	"strings"

	"charm.land/bubbles/v2/viewport"
	"github.com/charmbracelet/glamour"
	styles "github.com/charmbracelet/glamour/styles"
	"github.com/lucasb-eyer/go-colorful"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// chatAreaTopY is the terminal row where the chat viewport begins (below the
// one-line status bar).
const chatAreaTopY = 1

// FileOpenTarget marks a file-card header that can be opened in an external
// editor via ctrl+o or a mouse click on the "open in editor" hint.
type FileOpenTarget struct {
	Path       string
	Line       int
	HeaderLine int // 0-based logical line in viewport content
	HintStart  int // column where the "open in editor" hint begins (for mouse hit-test)
	HintEnd    int
}

// ToolExpandTarget marks a truncated tool-result card that can be expanded.
type ToolExpandTarget struct {
	MsgIndex  int
	StartLine int // 0-based logical line where the card begins
	EndLine   int // exclusive
	Expanded  bool
}

// ChatMsg is a rendered, display-ready chat message.
//
//nolint:revive // 9.5 widget name; callers use ChatMsg across chrome/proj/focus.
type ChatMsg struct {
	Role     string // "user" | "assistant" | "tool"
	Content  string // plain text (rendered to styled string in View)
	Thinking string // optional reasoning block (assistant only; not sent to LLM)

	// UsageLine is an optional compact footer for assistant turns
	// (e.g. "tokens: 1.2k↑ 300↓ · $0.0042"). Not sent to the LLM.
	UsageLine string

	// LiveJobs are display-only sub-agent status rows attached to a task
	// invoke message. Cleared when the host is frozen into Content. Not
	// sent to the LLM.
	LiveJobs []SubagentLiveEntry
}

// ChatModel is the scrollable messages area. Update, scroll, and mouse-wheel
// forwarding live in chat_update.go. Render cache, viewport content assembly,
// and FileOpenTarget hit-test live in chat_content.go and chat_cards.go.
//
//nolint:revive // 9.5 widget name; App.chat is the field, ChatModel is the type.
type ChatModel struct {
	vp            viewport.Model
	messages      []ChatMsg
	width         int
	height        int
	renderer      *glamour.TermRenderer
	spinning      bool   // true while the LLM is generating
	spinnerFrame  string // current spinner glyph
	toolRunning   bool   // true while a tool (e.g. task) is executing
	toolProgress  string // live progress sub-line for the active tool call
	inlineConfirm string // permission prompt rendered inline below messages
	cwd           string // working directory used to compute relative diff paths
	shellName     string // login-shell basename for bash-card headers (default "sh")

	subagentLive           []SubagentLiveEntry // current bg wave (summary/notify)
	subagentLiveSummarized bool                // true after batch-complete summary
	liveByJob              map[string]int      // jobID → message index hosting LiveJobs

	toolOutputCompact bool         // truncate long tool bodies (default true)
	expandedMsgs      map[int]bool // per-message expand overrides (compact mode)
	openTargets       []FileOpenTarget
	expandTargets     []ToolExpandTarget
	contentLines      []string

	// blockCache holds the rendered output of each message, index-aligned with
	// messages. A nil entry (or missing index) is dirty and re-rendered on the
	// next build. Only static messages are cached; the streaming message and an
	// active tool-progress line are rendered fresh each frame. This keeps a
	// per-token/per-tick refresh from re-running glamour and Chroma over the
	// whole transcript, which otherwise dominates long sessions.
	blockCache []*renderedBlock

	// mdMemo is a single-entry cache for the most recently rendered markdown
	// body. During streaming the last message is re-rendered every frame; the
	// memo skips glamour on spinner ticks where the content did not change.
	mdMemoKey string
	mdMemoVal string

	// cacheTheme is the theme.Name the block cache was painted with.
	// View(th) rebuilds when it differs so cards follow the argument, not
	// theme.Active().
	cacheTheme string
}

// NewChatModel creates a chat area model.
func NewChatModel() ChatModel {
	vp := viewport.New()
	vp.SoftWrap = true
	return ChatModel{vp: vp, toolOutputCompact: true}
}

// SetShellName sets the login-shell basename shown on bash result cards.
func (m *ChatModel) SetShellName(name string) {
	if name == "" {
		name = "sh"
	}
	if m.shellName == name {
		return
	}
	m.shellName = name
	m.resetRenderCaches()
}

// SetCwd sets the working directory used to display file paths in diff cards.
// Cached blocks embed cwd-relative paths, so drop them on change.
func (m *ChatModel) SetCwd(dir string) {
	if m.cwd == dir {
		return
	}
	m.cwd = dir
	m.resetRenderCaches()
}

// SetToolOutputCompact enables or disables compact tool-result rendering.
// When compact, long bodies are truncated unless expanded via ToggleExpandMessage.
func (m *ChatModel) SetToolOutputCompact(compact bool) {
	if m.toolOutputCompact == compact {
		return
	}
	m.toolOutputCompact = compact
	m.resetRenderCaches()
	m.refreshContent(m.paintTheme())
}

// ToolOutputCompact reports whether compact tool-result rendering is active.
func (m ChatModel) ToolOutputCompact() bool { return m.toolOutputCompact }

// ToggleExpandMessage flips the expand override for a tool-result message.
// Returns false when the index is out of range or not a tool result.
func (m *ChatModel) ToggleExpandMessage(msgIndex int) bool {
	if msgIndex < 0 || msgIndex >= len(m.messages) {
		return false
	}
	msg := m.messages[msgIndex]
	if msg.Role != "tool" {
		return false
	}
	if !strings.HasPrefix(msg.Content, "✓ ") && !strings.HasPrefix(msg.Content, "⚠ ") {
		return false
	}
	if m.expandedMsgs == nil {
		m.expandedMsgs = make(map[int]bool)
	}
	m.expandedMsgs[msgIndex] = !m.expandedMsgs[msgIndex]
	m.invalidateBlock(msgIndex)
	m.refreshContent(m.paintTheme())
	return true
}

// ExpandVisibleOrLast toggles expand on the topmost truncated tool card in the
// viewport, or the last expandable tool result if none is visible.
func (m *ChatModel) ExpandVisibleOrLast() bool {
	if idx, ok := m.visibleExpandIndex(); ok {
		return m.ToggleExpandMessage(idx)
	}
	for i := len(m.expandTargets) - 1; i >= 0; i-- {
		if m.ToggleExpandMessage(m.expandTargets[i].MsgIndex) {
			return true
		}
	}
	return false
}

func (m ChatModel) visibleExpandIndex() (int, bool) {
	yOffset := m.vp.YOffset()
	bottom := yOffset + m.height
	var best *ToolExpandTarget
	for i := range m.expandTargets {
		t := &m.expandTargets[i]
		if t.EndLine <= yOffset || t.StartLine >= bottom {
			continue
		}
		if best == nil || t.StartLine < best.StartLine {
			best = t
		}
	}
	if best == nil {
		return 0, false
	}
	return best.MsgIndex, true
}

// glamourStyleName picks a built-in glamour palette from the active ulmi theme.
// Avoids WithAutoStyle, which queries the terminal and can leak OSC responses
// into the input field while the TUI owns stdin.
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

func (m *ChatModel) initRenderer(th theme.Theme) {
	wrap := m.width
	if wrap < 20 {
		wrap = 20
	}
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle(glamourStyleName(th)),
		glamour.WithWordWrap(wrap),
	)
	if err == nil {
		m.renderer = renderer
	}
}

// RefreshMarkdownStyle rebuilds the markdown renderer after a theme change.
func (m *ChatModel) RefreshMarkdownStyle() {
	if m.width <= 0 {
		return
	}
	m.initRenderer(m.paintTheme())
	m.resetRenderCaches()
	m.refreshContent(m.paintTheme())
}

// SetSize updates width/height.
func (m *ChatModel) SetSize(w, h int) {
	if w != m.width {
		m.width = w
		m.initRenderer(m.paintTheme())
		m.resetRenderCaches()
	}
	m.height = h
	m.vp.SetWidth(w)
	m.vp.SetHeight(h)
	m.refreshContent(m.paintTheme())
}

// AddMessage appends a complete message and scrolls to bottom.
func (m *ChatModel) AddMessage(role, content string) {
	m.messages = append(m.messages, ChatMsg{Role: role, Content: content})
	m.refreshContent(m.paintTheme())
	m.vp.GotoBottom()
}

// SetMessages replaces the chat transcript and scrolls to the bottom.
// Used by the sub-agent Session view to mirror a job's live transcript.
func (m *ChatModel) SetMessages(msgs []ChatMsg) {
	m.messages = slices.Clone(msgs)
	m.expandedMsgs = nil
	m.clearLiveState()
	m.reindexLiveByJob()
	m.resetRenderCaches()
	m.refreshContent(m.paintTheme())
	m.vp.GotoBottom()
}

// Messages returns a snapshot of the current chat messages.
func (m ChatModel) Messages() []ChatMsg {
	if len(m.messages) == 0 {
		return nil
	}
	out := make([]ChatMsg, len(m.messages))
	for i, msg := range m.messages {
		out[i] = msg
		if len(msg.LiveJobs) > 0 {
			out[i].LiveJobs = slices.Clone(msg.LiveJobs)
		}
	}
	return out
}

// Clear removes all messages and resets the viewport to the top.
func (m *ChatModel) Clear() {
	m.messages = nil
	m.expandedMsgs = nil
	m.clearLiveState()
	m.resetRenderCaches()
	m.refreshContent(m.paintTheme())
	m.vp.GotoTop()
}

// RemoveLastMessage removes the last message from the chat, if any.
// Used when retrying a failed LLM request to discard the empty/partial
// assistant placeholder before opening a fresh stream.
func (m *ChatModel) RemoveLastMessage() {
	if len(m.messages) == 0 {
		return
	}
	last := len(m.messages) - 1
	if m.expandedMsgs != nil {
		delete(m.expandedMsgs, last)
	}
	m.messages = m.messages[:last]
	m.reindexLiveByJob()
	m.trimBlockCache()
	m.refreshContent(m.paintTheme())
}

// AppendToLast appends streaming tokens to the last (assistant) message.
func (m *ChatModel) AppendToLast(token string) {
	if len(m.messages) == 0 {
		m.messages = append(m.messages, ChatMsg{Role: "assistant"})
	}
	last := len(m.messages) - 1
	m.messages[last].Content += token
	m.invalidateBlock(last)
	m.refreshContentFollowBottom()
}

// AppendThinkingToLast appends reasoning tokens to the last assistant message.
func (m *ChatModel) AppendThinkingToLast(token string) {
	if len(m.messages) == 0 {
		m.messages = append(m.messages, ChatMsg{Role: "assistant"})
	}
	last := len(m.messages) - 1
	m.messages[last].Thinking += token
	m.invalidateBlock(last)
	m.refreshContentFollowBottom()
}

// paintTheme is the palette mutators use when they rebuild off View.
// After the first View(th), cacheTheme matches that argument; before that
// it is mocha so chat*.go does not call theme.Active().
func (m ChatModel) paintTheme() theme.Theme {
	return theme.LoadOrDefault(m.cacheTheme)
}

// View renders the chat area. Cards are rebuilt when th.Name does not match
// the cache so View follows its argument, not theme.Active().
func (m ChatModel) View(th theme.Theme) string {
	if m.cacheTheme != th.Name {
		c := m
		c.resetRenderCaches()
		c.initRenderer(th)
		c.refreshContent(th)
		return c.vp.View()
	}
	return m.vp.View()
}

// SetInlineConfirm injects a permission-request block below the messages.
// Call with the rendered ConfirmModel.View() when a confirm is required.
func (m *ChatModel) SetInlineConfirm(s string) {
	m.inlineConfirm = s
	m.refreshContentFollowBottom()
}

// ClearInlineConfirm removes the inline permission-request block.
func (m *ChatModel) ClearInlineConfirm() {
	m.inlineConfirm = ""
	m.refreshContent(m.paintTheme())
}

// SetToolRunning toggles the live indicator on the latest tool-call line.
func (m *ChatModel) SetToolRunning(running bool, progress string) {
	m.toolRunning = running
	m.toolProgress = progress
	m.refreshContent(m.paintTheme())
	if running {
		m.vp.GotoBottom()
	}
}

// LastAssistantText returns the plain-text content of the most recent
// assistant message, or an empty string if none exists yet.
func (m ChatModel) LastAssistantText() string {
	for i := len(m.messages) - 1; i >= 0; i-- {
		if m.messages[i].Role == "assistant" {
			return m.messages[i].Content
		}
	}
	return ""
}

// SetLastAssistantText replaces the content of the most recent assistant
// message. No-op when no assistant message exists.
func (m *ChatModel) SetLastAssistantText(text string) {
	for i := len(m.messages) - 1; i >= 0; i-- {
		if m.messages[i].Role == "assistant" {
			m.messages[i].Content = text
			m.invalidateBlock(i)
			m.refreshContent(m.paintTheme())
			return
		}
	}
}

// SetLastAssistantUsage sets the usage footer on the most recent assistant
// message. No-op when there is no assistant message.
func (m *ChatModel) SetLastAssistantUsage(line string) {
	for i := len(m.messages) - 1; i >= 0; i-- {
		if m.messages[i].Role != "assistant" {
			continue
		}
		m.messages[i].UsageLine = line
		m.invalidateBlock(i)
		m.refreshContent(m.paintTheme())
		return
	}
}

// ApplyTurnUsageLines attaches usage footers to assistant messages in order.
// lines[i] is applied to the i-th assistant message that has non-empty content.
// Extra lines or messages are ignored.
func (m *ChatModel) ApplyTurnUsageLines(lines []string) {
	if len(lines) == 0 {
		return
	}
	li := 0
	for i := range m.messages {
		if m.messages[i].Role != "assistant" || m.messages[i].Content == "" {
			continue
		}
		if li >= len(lines) {
			break
		}
		m.messages[i].UsageLine = lines[li]
		m.invalidateBlock(i)
		li++
	}
	if li > 0 {
		m.refreshContent(m.paintTheme())
	}
}
