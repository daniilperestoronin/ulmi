package composer

import (
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// EditorOverlayClosedMsg is emitted when the user cancels the editor overlay.
type EditorOverlayClosedMsg struct{}

// EditorOverlaySubmitMsg is emitted when the user submits text from the overlay.
type EditorOverlaySubmitMsg struct{ Text string }

// EditorOverlayModel is a full-screen textarea overlay for composing long
// prompts without leaving the TUI.  It embeds inputCore, sharing all
// @-mention chip highlighting with InputModel — they differ only in size,
// keybindings, and surrounding chrome.
type EditorOverlayModel struct {
	inputCore
	width  int
	height int
}

func editorOverlayBorderStyle(th theme.Theme) lipgloss.Style {
	t := th
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(t.BorderFocused))
}
func editorOverlayTitleStyle(th theme.Theme) lipgloss.Style {
	t := th
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(t.Accent)).
		Background(lipgloss.Color(t.StatusBarBg)).
		PaddingLeft(1).PaddingRight(1)
}
func editorOverlayHintStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted))
}

// NewEditorOverlayModel creates the overlay, pre-filled with seed text
// (typically the current main-input value so the user can keep editing).
func NewEditorOverlayModel(seed string) EditorOverlayModel {
	const placeholder = "Type your message here… (@ to attach a file)"
	core := newInputCore(placeholder, true) // plain Enter = newline
	if seed != "" {
		core.ta.SetValue(seed)
	}
	return EditorOverlayModel{inputCore: core}
}

// SetSize resizes the overlay.  h is the overlay's own height (may be less
// than the full terminal height when the @-picker is shown below it).
func (m *EditorOverlayModel) SetSize(w, h int) {
	m.width = w
	m.height = h
	// border: 2 rows/cols; title row + hint row: 2 more rows
	taH := h - 4
	if taH < 2 {
		taH = 2
	}
	m.ta.SetWidth(w - 2)
	m.ta.SetHeight(taH)
}

// Init satisfies tea.Model.
func (m EditorOverlayModel) Init() tea.Cmd { return textarea.Blink }

// Update handles keys for the overlay.
//   - Esc    → cancel (EditorOverlayClosedMsg)
//   - Ctrl+S → submit (EditorOverlaySubmitMsg)
//   - Enter  → insert newline (normal text-editor behaviour)
//
// Up/down/tab/enter when the @-picker is active are intercepted by App before
// this method is reached.
func (m EditorOverlayModel) Update(msg tea.Msg) (EditorOverlayModel, tea.Cmd) {
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "esc":
			return m, func() tea.Msg { return EditorOverlayClosedMsg{} }
		case "ctrl+s":
			text := strings.TrimSpace(m.Value())
			if text == "" {
				return m, func() tea.Msg { return EditorOverlayClosedMsg{} }
			}
			return m, func() tea.Msg { return EditorOverlaySubmitMsg{Text: text} }
		}
	}
	var cmd tea.Cmd
	m.inputCore, cmd = m.update(msg)
	return m, cmd
}

// View renders the full-screen overlay.
// The @-picker (when active) is rendered as a separate element below this
// box by App — not embedded here — so there is no overflow risk.
func (m EditorOverlayModel) View(th theme.Theme) string {
	m.applyPaint(th)
	title := editorOverlayTitleStyle(th).Render(" Editor ")
	hint := editorOverlayHintStyle(th).Render("  ctrl+s: send  esc: cancel  enter: newline  @: attach file")
	inner := title + "\n" + m.viewContent(th) + "\n" + hint
	return editorOverlayBorderStyle(th).Width(m.width).Height(m.height).Render(inner)
}
