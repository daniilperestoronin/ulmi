package status

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// StatusModel renders the one-line status bar at the top of the screen.
//
//nolint:revive // 9.5 widget name; App.status is the field, StatusModel is the type.
type StatusModel struct {
	width int

	Model         string // e.g. "ollama/smollm2:135m"
	Agent         string // e.g. "build"
	Mode          string // session mode: build|plan|ask
	PermPreset    string // optional: accept_edits|dont_ask (empty = manual)
	Tokens        int    // cumulative session tokens (input+output+cache)
	ContextUsed   int    // tokens filling the context window (live conversation estimate)
	ContextWindow int    // model's maximum context window (0 = unknown)
	Cost          float64
	Spinning      bool
	Copied        bool // transient: shows "✓ copied" flash in hints bar
	spinner       string

	// MCPConnected is the number of MCP servers in connected state.
	MCPConnected int
	// MCPTotal is the total number of configured MCP servers.
	MCPTotal int

	// SubagentsRunning is the number of running sub-agent jobs.
	SubagentsRunning int
	// SubagentsQueued is the number of pending (queued) sub-agent jobs.
	SubagentsQueued int

	// FocusBreadcrumb, when non-empty, replaces the normal status bar with a
	// sub-agent Session view header (e.g. "main › explore · running · 12s").
	FocusBreadcrumb string

	// Dir is the working directory to display in the left section of the bar.
	Dir string
	// DirDepth is the maximum number of trailing path segments to show.
	// Segments beyond this limit are replaced with "…". Default: 4.
	DirDepth int
}

// Style helpers take the palette passed into View(th). Package-level
// lipgloss vars are avoided because they would freeze colors at init.

func barStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Background(lipgloss.Color(th.StatusBarBg)).
		Foreground(lipgloss.Color(th.Normal)).
		PaddingLeft(1).
		PaddingRight(1)
}

func modelStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Background(lipgloss.Color(th.StatusBarBg)).Foreground(lipgloss.Color(th.Primary)).Bold(true)
}

func agentStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Background(lipgloss.Color(th.StatusBarBg)).Foreground(lipgloss.Color(th.Success))
}

func modeStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Background(lipgloss.Color(th.StatusBarBg)).Foreground(lipgloss.Color(th.Warning)).Bold(true)
}

func tokenStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Background(lipgloss.Color(th.StatusBarBg)).Foreground(lipgloss.Color(th.Warning))
}

// dimStyle is shared by status.go and chat.go (empty-state placeholder).
func dimStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Background(lipgloss.Color(th.StatusBarBg)).Foreground(lipgloss.Color(th.Muted))
}

// dimPlainStyle returns a muted style used for the chat empty-state and hints bar.
func dimPlainStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted))
}

func dirStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Background(lipgloss.Color(th.StatusBarBg)).Foreground(lipgloss.Color(th.Info))
}

func mcpStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Background(lipgloss.Color(th.StatusBarBg)).Foreground(lipgloss.Color(th.Success))
}

// truncateDir shortens path to at most depth trailing segments.
// The home directory prefix is replaced with "~".
// When truncation occurs "…/" is prepended.
func truncateDir(path string, depth int) string {
	if depth <= 0 {
		depth = 4
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if path == home {
			return "~"
		}
		if strings.HasPrefix(path, home+string(filepath.Separator)) {
			path = "~" + path[len(home):]
		}
	}
	// Split on the OS separator, keeping the leading separator/tilde intact.
	parts := strings.Split(path, string(filepath.Separator))
	// Remove any empty trailing element produced by a trailing slash.
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	if len(parts) <= depth {
		return path
	}
	return "…" + string(filepath.Separator) + strings.Join(parts[len(parts)-depth:], string(filepath.Separator))
}

// NewStatusModel creates a status bar with sensible defaults.
func NewStatusModel() StatusModel {
	return StatusModel{
		Agent:   "build",
		spinner: "⣾",
	}
}

// SetSize updates the width for rendering.
func (m *StatusModel) SetSize(w int) { m.width = w }

// TickSpinner advances the spinner frame.
func (m *StatusModel) TickSpinner(frame string) { m.spinner = frame }

// View renders the status bar as a styled string.
func (m StatusModel) View(th theme.Theme) string {
	if m.width == 0 {
		return ""
	}

	if m.FocusBreadcrumb != "" {
		return m.viewFocusBar(th)
	}

	ds := dimStyle(th)

	left := ""
	if m.Dir != "" {
		left = ds.Render("  ") + dirStyle(th).Render(truncateDir(m.Dir, m.DirDepth))
	}

	modelPart := ds.Render("model: ") + modelStyle(th).Render(m.Model)
	agentPart := ds.Render("  agent: ") + agentStyle(th).Render(m.Agent)
	modePart := ""
	if m.Mode != "" && m.Mode != "build" && m.Mode != "agent" {
		modePart = ds.Render("  mode: ") + modeStyle(th).Render(m.Mode)
	}
	presetPart := ""
	if m.PermPreset != "" {
		presetPart = ds.Render("  perms: ") + modeStyle(th).Render(m.PermPreset)
	}

	tokenPart := ""
	switch {
	case m.ContextWindow > 0 && m.ContextUsed > 0:
		pct := int(float64(m.ContextUsed) / float64(m.ContextWindow) * 100)
		if pct > 100 {
			pct = 100
		}
		tokenPart = ds.Render("  ctx: ") + tokenStyle(th).Render(
			fmt.Sprintf("%s/%s (%d%%)",
				formatTokens(m.ContextUsed),
				formatTokens(m.ContextWindow),
				pct,
			),
		)
	case m.Tokens > 0:
		tokenPart = ds.Render("  tokens: ") + tokenStyle(th).Render(formatTokens(m.Tokens))
	}
	costPart := ""
	if m.Cost > 0 {
		costPart = ds.Render("  $") + tokenStyle(th).Render(fmt.Sprintf("%.4f", m.Cost))
	}

	mcpPart := ""
	if m.MCPTotal > 0 {
		mcpLabel := fmt.Sprintf("%d/%d", m.MCPConnected, m.MCPTotal)
		mcpPart = ds.Render("  mcp: ") + mcpStyle(th).Render(mcpLabel)
	}

	taskPart := ""
	if m.SubagentsRunning > 0 || m.SubagentsQueued > 0 {
		glyph := m.spinner
		if glyph == "" {
			glyph = "⏳"
		}
		label := formatTasksCount(glyph, m.SubagentsRunning, m.SubagentsQueued)
		taskPart = ds.Render("  tasks: ") + tokenStyle(th).Render(label)
	}

	right := modelPart + agentPart + modePart + presetPart + tokenPart + costPart + mcpPart + taskPart

	// Fill remaining space so the bar spans full width.
	fill := m.width - lipgloss.Width(left) - lipgloss.Width(right) - 2 // -2 for padding
	if fill < 0 {
		fill = 0
	}
	gap := ds.Render(repeatSpace(fill))

	return barStyle(th).Width(m.width).Render(left + gap + right)
}

func (m StatusModel) viewFocusBar(th theme.Theme) string {
	ds := dimStyle(th)
	left := ds.Render("  ") + agentStyle(th).Render(m.FocusBreadcrumb)
	fill := m.width - lipgloss.Width(left) - 2
	if fill < 0 {
		fill = 0
	}
	return barStyle(th).Width(m.width).Render(left + ds.Render(repeatSpace(fill)))
}

func formatTasksCount(glyph string, running, queued int) string {
	switch {
	case running > 0 && queued > 0:
		return fmt.Sprintf("%s %dr/%dq", glyph, running, queued)
	case running > 0:
		return fmt.Sprintf("%s %d", glyph, running)
	default:
		return fmt.Sprintf("%d queued", queued)
	}
}

func formatTokens(n int) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	}
	if n >= 1000 {
		return fmt.Sprintf("%.1fK", float64(n)/1000)
	}
	return strconv.Itoa(n)
}

func repeatSpace(n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = ' '
	}
	return string(b)
}

// HintsState carries all contextual flags that determine which hints to show.
type HintsState struct {
	// Streaming is true while the LLM is generating a response.
	Streaming bool
	// ToolRunning is true while tools (e.g. task) are executing.
	ToolRunning bool
	// ToolRunningSoft allows queuing after a long foreground tool run.
	ToolRunningSoft bool
	// QueuedMessages is the number of user messages waiting to send.
	QueuedMessages int
	// ShowTaskPanel is true when the pinned tasks strip is visible.
	ShowTaskPanel bool
	// SessionFocus is true when the full-screen sub-agent Session view is open.
	SessionFocus bool
	// SessionRunning is true when the focused sub-agent accepts steer input.
	SessionRunning bool
	// SessionResumable is true when the focused job can be resumed with a new prompt.
	SessionResumable bool
	// LeaderMode is true after the leader key has been pressed.
	LeaderMode bool
	// ShowModels is true when the model picker overlay is open.
	ShowModels bool
	// ShowAgents is true when the agent picker overlay is open.
	ShowAgents bool
	// ShowHelp is true when the help overlay is open.
	ShowHelp bool
	// ShowDetails is true when the details panel overlay is open.
	ShowDetails bool
	// ShowEditorOverlay is true when the full-screen editor overlay is open.
	ShowEditorOverlay bool
	// ExitConfirm is true when waiting for exit confirmation.
	ExitConfirm bool
	// ShowConfirm is true when a permission request is waiting for y/n.
	ShowConfirm bool
	// ChatAtBottom is false when the user has scrolled up in the chat history.
	ChatAtBottom bool
	// Copied is the transient "✓ copied" flash state.
	Copied bool
	// ShowRetry is true when the inline retry dialog is visible in the chat.
	ShowRetry bool
	// MouseEnabled reflects current mouse-capture mode.
	MouseEnabled bool
	// BashRunning is true while a foreground bash command is executing.
	BashRunning bool
	// LeaderKey is the human-readable leader key label used in hints.
	LeaderKey string
	// Width is the terminal width for rendering.
	Width int
}

// HintsView returns the one-line hints bar at the bottom of the screen.
// The displayed hint is chosen from the most urgent active state.
func HintsView(s HintsState, th theme.Theme) string { //nolint:cyclop // hint line depends on overlay and agent state
	lk := "ctrl+x"
	if s.LeaderKey != "" {
		lk = s.LeaderKey
	}

	var hints string
	switch {
	case s.Copied:
		hints = "  ✓ copied to clipboard"
	case s.SessionFocus:
		switch {
		case s.SessionRunning:
			hints = "  enter: steer  esc: Steer/Cancel/Abort  ↑↓/pgup/pgdn: scroll  ctrl+j: newline"
		case s.SessionResumable:
			hints = "  enter: resume in foreground  esc: back to main  ↑↓/pgup/pgdn: scroll  ctrl+j: newline"
		default:
			hints = "  esc: back to main  ↑↓/pgup/pgdn: scroll  ·  composer hidden"
		}
	case s.ShowConfirm:
		hints = "  ←→/tab: select  enter: confirm  y: allow  n: deny"
		if !s.ChatAtBottom {
			hints += "  ↕ pgup/pgdn: scroll history"
		}
	case s.ShowRetry:
		hints = "  [r] retry  [esc] dismiss  —  request failed"
		if !s.ChatAtBottom {
			hints += "  ↕ pgup/pgdn: scroll history"
		}
	case s.ExitConfirm:
		hints = "  quit while generating?  y: yes  n / esc: cancel"
	case s.ShowEditorOverlay:
		hints = "  ctrl+s: send  esc: cancel  ctrl+j / alt+enter: newline"
	case s.ShowModels, s.ShowAgents:
		hints = "  ↑↓: navigate  /: filter  enter: select  esc: close"
	case s.ShowHelp:
		hints = "  ←→: page  esc / q: close"
	case s.ShowDetails:
		hints = "  esc / q: close"
	case s.BashRunning:
		hints = "  /ps: shells  ctrl+c: interrupt"
	case s.ToolRunning || s.ToolRunningSoft:
		hints = "  /tasks: monitor  esc: cancel  ctrl+c: interrupt"
		if s.QueuedMessages > 0 {
			hints += fmt.Sprintf("  ↑ edit queue  (%d queued)", s.QueuedMessages)
		}
		hints += chromePanelHint(s)
		if !s.ChatAtBottom {
			hints += "  ↕ pgup/pgdn: scroll history"
		}
	case s.LeaderMode:
		hints = "  " + lk + " →  h: help  n: new  m: models  a: mode  d: details  l: sessions  t: themes  e: $EDITOR  u: undo  r: redo  q: quit"
	case s.Streaming:
		hints = "  ctrl+c: interrupt  " + lk + " q: quit"
		if s.QueuedMessages > 0 {
			hints += fmt.Sprintf("  ↑ edit queue  (%d queued)", s.QueuedMessages)
		}
		hints += chromePanelHint(s)
	case s.MouseEnabled:
		hints = "  " + lk + ": leader key  " + lk + " h: help  shift+tab: change mode  ctrl+c: quit  scroll: on  ctrl+s: select mode  ctrl+y: copy  ctrl+o: open file"
		hints += chromePanelHint(s)
	default:
		hints = "  " + lk + ": leader key  " + lk + " h: help  shift+tab: change mode  ctrl+c: quit  ctrl+s: scroll  enter: send  ! shell  alt+enter: newline  ctrl+y: copy"
		hints += chromePanelHint(s)
	}
	return dimPlainStyle(th).Width(s.Width).Render(hints)
}

func chromePanelHint(s HintsState) string {
	if s.QueuedMessages > 0 || s.ShowTaskPanel {
		return "  tab: focus panels"
	}
	return ""
}
