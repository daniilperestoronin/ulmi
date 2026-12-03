// Package strip holds inline chat strips: permission confirm, retry, question, and live terminal.
package strip

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// ConfirmDecision is how the user approved a permission prompt.
type ConfirmDecision int

const (
	// ConfirmOnce approves only this tool call.
	ConfirmOnce ConfirmDecision = iota
	// ConfirmSession approves matching calls for the rest of the session.
	ConfirmSession
	// ConfirmPersist approves matching calls and saves a config rule.
	ConfirmPersist
)

// ConfirmApprovedMsg is emitted when the user approves a tool call.
type ConfirmApprovedMsg struct {
	Decision ConfirmDecision
}

// ConfirmDeniedMsg is emitted when the user presses n/N/Esc to deny.
type ConfirmDeniedMsg struct{}

func confirmBorderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Error)).
		Padding(1, 3)
}
func confirmTitleStyle(th theme.Theme) lipgloss.Style {
	t := th
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.Error)).
		Bold(true)
}
func confirmToolNameStyle(th theme.Theme) lipgloss.Style {
	t := th
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.Warning)).
		Bold(true)
}
func confirmCommandStyle(th theme.Theme) lipgloss.Style {
	t := th
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.Normal)).
		Background(lipgloss.Color(t.StatusBarBg)).
		Padding(0, 1)
}
func confirmHintStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Muted))
}
func confirmButtonFocused(th theme.Theme, fg string) lipgloss.Style {
	t := th
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(t.Background)).
		Background(lipgloss.Color(fg)).
		Bold(true).
		Padding(0, 2)
}
func confirmButtonNormal(fg string) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(fg)).
		Padding(0, 2)
}

// confirmAction represents a selectable action in the confirm dialog.
type confirmAction int

const (
	confirmAllow confirmAction = iota
	confirmSession
	confirmPersist
	confirmDeny
)

// ConfirmModel is a modal overlay that asks the user to approve or deny a tool call.
type ConfirmModel struct {
	toolName  string // e.g. "bash"
	subject   string // command or file path being acted on
	agent     string // optional sub-agent label
	queue     int    // remaining items after this one (for "2 more…" display)
	width     int
	focused   confirmAction
	pattern   string // suggested always-allow pattern
	persistOK bool   // show Always global when true
}

// NewConfirmModel creates a ConfirmModel for the given tool call.
// queue is the number of additional "ask"-level calls waiting after this one.
func NewConfirmModel(toolName, subject string, queue, width int) ConfirmModel {
	return ConfirmModel{
		toolName: toolName,
		subject:  subject,
		queue:    queue,
		width:    width,
		focused:  confirmAllow,
	}
}

// NewConfirmModelForAgent creates a confirm dialog labeled with the sub-agent name.
func NewConfirmModelForAgent(agent, toolName, subject string, queue, width int) ConfirmModel {
	m := NewConfirmModel(toolName, subject, queue, width)
	m.agent = agent
	return m
}

// WithAllowPattern configures Always session / Always global options.
// Empty pattern hides both always actions. persistOK=false hides Always global.
func (m ConfirmModel) WithAllowPattern(pattern string, persistOK bool) ConfirmModel {
	m.pattern = strings.TrimSpace(pattern)
	m.persistOK = persistOK && m.pattern != ""
	if !m.actionAvailable(m.focused) {
		m.focused = confirmAllow
	}
	return m
}

// Pattern returns the suggested always-allow pattern, if any.
func (m ConfirmModel) Pattern() string { return m.pattern }

// SetWidth updates the overlay width.
func (m *ConfirmModel) SetWidth(w int) { m.width = w }

// Init satisfies tea.Model.
func (m ConfirmModel) Init() tea.Cmd { return nil }

// Update handles key presses: y/a/A/n shortcuts, arrow/tab navigation, enter.
func (m ConfirmModel) Update(msg tea.Msg) (ConfirmModel, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch kp.String() {
	case "y", "Y":
		return m, approveCmd(ConfirmOnce)
	case "a":
		if m.pattern != "" {
			return m, approveCmd(ConfirmSession)
		}
	case "A":
		if m.persistOK {
			return m, approveCmd(ConfirmPersist)
		}
		if m.pattern != "" {
			return m, approveCmd(ConfirmSession)
		}
	case "n", "N", "esc":
		return m, func() tea.Msg { return ConfirmDeniedMsg{} }
	case "left", "h":
		m.focused = m.prevAction(m.focused)
		return m, nil
	case "right", "tab", "l":
		m.focused = m.nextAction(m.focused)
		return m, nil
	case "enter":
		return m, m.enterCmd()
	}
	return m, nil
}
func approveCmd(d ConfirmDecision) tea.Cmd {
	return func() tea.Msg { return ConfirmApprovedMsg{Decision: d} }
}
func (m ConfirmModel) enterCmd() tea.Cmd {
	switch m.focused {
	case confirmSession:
		return approveCmd(ConfirmSession)
	case confirmPersist:
		return approveCmd(ConfirmPersist)
	case confirmDeny:
		return func() tea.Msg { return ConfirmDeniedMsg{} }
	default:
		return approveCmd(ConfirmOnce)
	}
}
func (m ConfirmModel) actionAvailable(a confirmAction) bool {
	switch a {
	case confirmAllow, confirmDeny:
		return true
	case confirmSession:
		return m.pattern != ""
	case confirmPersist:
		return m.persistOK
	default:
		return false
	}
}
func (m ConfirmModel) nextAction(cur confirmAction) confirmAction {
	order := m.actionOrder()
	for i, a := range order {
		if a == cur {
			return order[(i+1)%len(order)]
		}
	}
	return confirmAllow
}
func (m ConfirmModel) prevAction(cur confirmAction) confirmAction {
	order := m.actionOrder()
	for i, a := range order {
		if a == cur {
			return order[(i-1+len(order))%len(order)]
		}
	}
	return confirmAllow
}
func (m ConfirmModel) actionOrder() []confirmAction {
	out := []confirmAction{confirmAllow}
	if m.pattern != "" {
		out = append(out, confirmSession)
	}
	if m.persistOK {
		out = append(out, confirmPersist)
	}
	out = append(out, confirmDeny)
	return out
}

// View renders the confirmation dialog.
func (m ConfirmModel) View(th theme.Theme) string {
	border := confirmBorderStyle(th).Width(max(40, m.width))
	maxW := border.GetWidth() - border.GetHorizontalFrameSize()

	var sb strings.Builder

	sb.WriteString(confirmTitleStyle(th).Render("⚠  Permission Required"))
	sb.WriteString("\n\n")

	if m.agent != "" {
		fmt.Fprintf(&sb, "Sub-agent %s wants to run %s:\n\n",
			confirmToolNameStyle(th).Render(m.agent),
			confirmToolNameStyle(th).Render(m.toolName))
	} else {
		fmt.Fprintf(&sb, "The agent wants to run %s:\n\n",
			confirmToolNameStyle(th).Render(m.toolName))
	}

	subject := m.subject
	if !strings.Contains(subject, "\n") && len(subject) > maxW-4 {
		subject = subject[:maxW-7] + "..."
	}
	sb.WriteString(confirmCommandStyle(th).Width(maxW).Render(subject))
	sb.WriteString("\n\n")

	if m.pattern != "" {
		sb.WriteString(confirmHintStyle(th).Render("Will remember: " + m.pattern))
		if !m.persistOK {
			sb.WriteString(confirmHintStyle(th).Render("  (global disabled — too broad)"))
		}
		sb.WriteString("\n\n")
	}

	if m.queue > 0 {
		sb.WriteString(confirmHintStyle(th).Render(fmt.Sprintf("(%d more request(s) after this)\n\n", m.queue)))
	}

	sb.WriteString(m.renderButtons(th, maxW))

	return border.Render(sb.String())
}
func (m ConfirmModel) renderButtons(th theme.Theme, maxW int) string {
	t := th
	type btn struct {
		action confirmAction
		label  string
		fg     string
	}
	var buttons []btn
	buttons = append(buttons, btn{action: confirmAllow, label: "Allow (y)", fg: t.Success})
	if m.pattern != "" {
		buttons = append(buttons, btn{action: confirmSession, label: "Always session (a)", fg: t.Accent})
	}
	if m.persistOK {
		buttons = append(buttons, btn{action: confirmPersist, label: "Always global (A)", fg: t.Accent})
	}
	buttons = append(buttons, btn{action: confirmDeny, label: "Deny (n)", fg: t.Error})

	parts := make([]string, 0, len(buttons))
	for _, b := range buttons {
		label := "  " + b.label
		if m.focused == b.action {
			label = "▸ " + b.label
			parts = append(parts, confirmButtonFocused(th, b.fg).Render(label))
		} else {
			parts = append(parts, confirmButtonNormal(b.fg).Render(label))
		}
	}

	joined := strings.Join(parts, "  ")
	// Wrap to two rows when the single-line layout is too wide.
	plainLen := 0
	for _, b := range buttons {
		plainLen += len(b.label) + 6
	}
	if plainLen <= maxW || len(parts) <= 2 {
		return joined
	}
	mid := (len(parts) + 1) / 2
	return strings.Join(parts[:mid], "  ") + "\n" + strings.Join(parts[mid:], "  ")
}
