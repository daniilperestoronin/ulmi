package composer

import (
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/prompthistory"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/shell"
)

// SendMsg is emitted when the user presses Enter to submit the prompt.
type SendMsg struct{ Text string }

const (
	defaultInputPlaceholder = "Type your message… (enter to send, / command, ! shell, @ file, $ skill)"
	shellInputPlaceholder   = "! command… (enter to run, esc to exit shell mode)"
)

// InputModel wraps a multi-line textarea for the main chat input.
// Enter sends; Ctrl+Enter / Alt+Enter / Shift+Enter / Ctrl+J insert a newline.
// @-mention chips and file-picker integration are handled by the embedded
// inputCore, which is shared with EditorOverlayModel.
type InputModel struct {
	inputCore
	width  int
	height int
	hist   *prompthistory.Navigator
}

func inputBorderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Border))
}
func inputFocusedBorderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.BorderFocused))
}
func inputShellBorderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Accent))
}
func inputShellFocusedBorderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Accent)).
		Bold(true)
}

// NewInputModel creates the main chat input component.
func NewInputModel() InputModel {
	return InputModel{inputCore: newInputCore(defaultInputPlaceholder, false)}
}

// SetHistoryNavigator attaches a prompt-history navigator for ↑/↓ recall.
// Pass nil to disable recall.
func (m *InputModel) SetHistoryNavigator(nav *prompthistory.Navigator) {
	m.hist = nav
}

// HistoryNavigator returns the attached navigator (may be nil).
func (m InputModel) HistoryNavigator() *prompthistory.Navigator {
	return m.hist
}

// SetSize resizes the textarea to fit the available space.
func (m *InputModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	// account for border (2 cols, 2 rows)
	m.ta.SetWidth(w - 2)
	m.ta.SetHeight(h - 2)
}

// Init satisfies tea.Model.
func (m InputModel) Init() tea.Cmd { return textarea.Blink }

// SyncShellChrome updates the placeholder to reflect shell-mode state.
func (m *InputModel) SyncShellChrome() {
	if shell.IsShell(m.Value()) {
		m.ta.Placeholder = shellInputPlaceholder
	} else {
		m.ta.Placeholder = defaultInputPlaceholder
	}
}

// Placeholder returns the current textarea placeholder text.
func (m InputModel) Placeholder() string {
	return m.ta.Placeholder
}

// SetValue replaces the textarea content and moves the cursor to the end.
func (m *InputModel) SetValue(s string) {
	m.ta.SetValue(s)
	m.ta.MoveToEnd()
	m.SyncShellChrome()
}

// Update handles textarea messages and intercepts the send key.
//
// Send trigger:
//   - Enter (plain, no modifiers) — works in all terminals, including PTY/xterm
//
// Newline triggers (in order of universal reliability):
//   - Ctrl+J     — always works (\n is always distinct from Enter \r)
//   - Ctrl+Enter — works in Kitty-protocol terminals (Ghostty, WezTerm, …)
//   - Alt+Enter  — works when Option/Alt acts as Meta key
//   - Shift+Enter — works in Kitty-protocol terminals.
func (m InputModel) Update(msg tea.Msg) (InputModel, tea.Cmd) {
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		// Only plain Enter (no modifier) triggers send.
		isSend := kp.Code == tea.KeyEnter && kp.Mod == 0
		if isSend {
			text := strings.TrimSpace(m.Value())
			if text != "" {
				if m.hist != nil {
					m.hist.Accept()
				}
				m.Reset()
				return m, func() tea.Msg { return SendMsg{Text: text} }
			}
			return m, nil
		}

		key := kp.String()
		if key == "up" && m.canHistoryUp() {
			if text, ok := m.hist.Up(m.Value()); ok {
				m.SetValue(text)
			}
			return m, nil
		}
		if key == "down" && m.canHistoryDown() {
			if text, ok := m.hist.Down(); ok {
				m.SetValue(text)
			}
			return m, nil
		}
		// Typing while browsing accepts the recalled text as a new draft base.
		if m.hist != nil && m.hist.Browsing() && key != "up" && key != "down" {
			m.hist.Accept()
		}
	}

	var cmd tea.Cmd
	m.inputCore, cmd = m.update(msg)
	m.SyncShellChrome()
	return m, cmd
}

// View renders the textarea with a border and @-mention highlights.
func (m InputModel) View(th theme.Theme) string {
	m.applyPaint(th)
	var borderS lipgloss.Style
	switch {
	case shell.IsShell(m.Value()) && m.Focused():
		borderS = inputShellFocusedBorderStyle(th)
	case shell.IsShell(m.Value()):
		borderS = inputShellBorderStyle(th)
	case m.Focused():
		borderS = inputFocusedBorderStyle(th)
	default:
		borderS = inputBorderStyle(th)
	}
	return borderS.Width(m.width).Render(m.viewContent(th))
}

// canHistoryUp is true when ↑ should recall history instead of moving the cursor.
func (m InputModel) canHistoryUp() bool {
	if m.hist == nil || !m.hist.CanUp() {
		return false
	}
	if m.hist.Browsing() {
		return true
	}
	if strings.TrimSpace(m.Value()) == "" {
		return true
	}
	return m.atFirstVisualRow()
}

// canHistoryDown is true only while browsing history (↓ restores newer/draft).
func (m InputModel) canHistoryDown() bool {
	return m.hist != nil && m.hist.Browsing()
}
func (m InputModel) atFirstVisualRow() bool {
	if m.ta.Line() != 0 {
		return false
	}
	return m.ta.LineInfo().RowOffset == 0
}
