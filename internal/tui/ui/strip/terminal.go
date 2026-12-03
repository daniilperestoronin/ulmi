package strip

import (
	"fmt"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// BashOutputMsg carries a chunk of real-time output from a running command.
type BashOutputMsg struct {
	CallID string
	Chunk  string
}

// BashDoneMsg signals that a bash command has finished execution.
type BashDoneMsg struct {
	CallID   string
	Output   string // full accumulated output for LLM history
	ExitCode int
	IsError  bool
	ErrMsg   string // non-empty when the command failed to start
}

// BashStartedMsg is sent once the child process is running, carrying its PID.
type BashStartedMsg struct {
	CallID string
	PID    int
}

// BashInputMsg carries a line of user input destined for the running process.
type BashInputMsg struct {
	Data string
}

// maxTermHeight is the maximum number of visible rows in the terminal card.
const maxTermHeight = 16

// ── Styles ────────────────────────────────────────────────────────────────────

func termBorderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Accent)).
		MarginLeft(2)
}

// TermHeaderStyle is the ❯ shell label on live and transcript bash cards.
func TermHeaderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Accent)).
		Bold(true)
}

// TermCommandStyle is the command text next to the shell label.
func TermCommandStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Normal))
}

// TermExitOKStyle is the success footer on a bash card.
func TermExitOKStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Success))
}

// TermExitErrStyle is the error footer on a bash card.
func TermExitErrStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Error))
}
func termScrollStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Muted))
}
func termSpinnerStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Info))
}

// ── Model ─────────────────────────────────────────────────────────────────────

// TerminalModel renders a live, scrollable terminal card for bash commands.
type TerminalModel struct {
	vp       viewport.Model
	shell    string
	command  string
	callID   string
	output   strings.Builder
	running  bool
	exitCode int
	failed   bool
	errMsg   string
	width    int
}

// NewTerminalModel creates a terminal view for the given command.
func NewTerminalModel(shell, command, callID string, width int) TerminalModel {
	vp := viewport.New()
	vp.SoftWrap = true

	cardW := width - 6
	if cardW < 30 {
		cardW = 30
	}
	vp.SetWidth(cardW)
	vp.SetHeight(maxTermHeight)

	return TerminalModel{
		vp:      vp,
		shell:   shell,
		command: command,
		callID:  callID,
		running: true,
		width:   width,
	}
}

// SetWidth updates the component width.
func (m *TerminalModel) SetWidth(w int) {
	m.width = w
	cardW := w - 6
	if cardW < 30 {
		cardW = 30
	}
	m.vp.SetWidth(cardW)
}

// AppendOutput adds a chunk of real-time output and scrolls to the bottom.
func (m *TerminalModel) AppendOutput(chunk string) {
	m.output.WriteString(chunk)
	m.vp.SetContent(m.output.String())
	m.vp.GotoBottom()
}

// Finish marks the command as completed with the given exit state.
func (m *TerminalModel) Finish(exitCode int, failed bool, errMsg string) {
	m.running = false
	m.exitCode = exitCode
	m.failed = failed
	m.errMsg = errMsg
	m.vp.SetContent(m.output.String())
	m.vp.GotoBottom()
}

// FullOutput returns the accumulated output string.
func (m *TerminalModel) FullOutput() string {
	return m.output.String()
}

// IsRunning returns true if the command is still executing.
func (m *TerminalModel) IsRunning() bool {
	return m.running
}

// CallID returns the tool call ID associated with this terminal.
func (m *TerminalModel) CallID() string {
	return m.callID
}

// Command returns the command string being executed.
func (m *TerminalModel) Command() string {
	return m.command
}

// Init satisfies tea.Model.
func (m TerminalModel) Init() tea.Cmd { return nil }

// Update handles viewport scroll messages.
func (m TerminalModel) Update(msg tea.Msg) (TerminalModel, tea.Cmd) {
	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	return m, cmd
}

// View renders the terminal card with header, scrollable body, and footer.
func (m TerminalModel) View(th theme.Theme) string {
	scrollPct := -1
	if m.vp.TotalLineCount() > maxTermHeight {
		scrollPct = int(m.vp.ScrollPercent() * 100)
	}
	return RenderTerminalCard(th, TerminalCard{
		Shell:     m.shell,
		Command:   m.command,
		Body:      m.vp.View(),
		Running:   m.running,
		ExitCode:  m.exitCode,
		Failed:    m.failed,
		ErrMsg:    m.errMsg,
		Width:     m.width,
		ScrollPct: scrollPct,
	})
}

// TerminalCard is the shared chrome for live bash / ! cards (chat + /ps).
type TerminalCard struct {
	Shell     string
	Command   string
	Body      string // pre-rendered body lines (viewport or plain text)
	Running   bool
	ExitCode  int
	Failed    bool
	ErrMsg    string
	Width     int
	ScrollPct int  // 0–100, or -1 to hide the scroll indicator
	Flush     bool // when true, Width is the exact border width (no chat margin)
}

// RenderTerminalCard draws the bordered terminal card used in chat and /ps.
func RenderTerminalCard(th theme.Theme, c TerminalCard) string {
	cardW := c.Width
	border := termBorderStyleFlush(th)
	if !c.Flush {
		cardW = c.Width - 4
		border = termBorderStyle(th)
	}
	if cardW < 30 {
		cardW = 30
	}

	var sb strings.Builder

	shellLabel := TermHeaderStyle(th).Render(fmt.Sprintf("❯ %s", c.Shell))
	cmd := c.Command
	maxCmdLen := cardW - lipgloss.Width(shellLabel) - 6
	if maxCmdLen > 0 && len(cmd) > maxCmdLen {
		cmd = cmd[:maxCmdLen-3] + "..."
	}
	fmt.Fprintf(&sb, "%s  %s\n", shellLabel, TermCommandStyle(th).Render(cmd))
	sb.WriteString(c.Body)
	sb.WriteByte('\n')

	switch {
	case c.Running:
		sb.WriteString(termSpinnerStyle(th).Render("● running"))
	case c.Failed && c.ErrMsg != "":
		sb.WriteString(TermExitErrStyle(th).Render(fmt.Sprintf("✕ %s", c.ErrMsg)))
	case c.ExitCode != 0:
		sb.WriteString(TermExitErrStyle(th).Render(fmt.Sprintf("exit: %d", c.ExitCode)))
	default:
		sb.WriteString(TermExitOKStyle(th).Render("exit: 0"))
	}
	if c.ScrollPct >= 0 {
		sb.WriteString(termScrollStyle(th).Render(fmt.Sprintf("  ↕ %d%%", c.ScrollPct)))
	}

	return border.Width(cardW).Render(sb.String())
}
func termBorderStyleFlush(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Accent))
}

// FormatTerminalBody pads/truncates output to a fixed body height for card use
// outside the live viewport (e.g. /ps attach).
func FormatTerminalBody(output string, height, width int) string {
	if height <= 0 {
		height = maxTermHeight
	}
	if width < 10 {
		width = 10
	}
	output = strings.ReplaceAll(output, "\r\n", "\n")
	output = strings.ReplaceAll(output, "\r", "\n")
	lines := strings.Split(output, "\n")
	if len(lines) > height {
		lines = lines[len(lines)-height:]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	for i, line := range lines {
		if ansi.StringWidth(line) > width {
			lines[i] = ansi.Truncate(line, width, "…")
		}
	}
	return strings.Join(lines, "\n")
}
