package ops

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

func (m PsModel) updatePeek(kp tea.KeyPressMsg) (PsModel, tea.Cmd) {
	switch kp.String() {
	case "esc", "q", "h", " ", "space":
		m.mode = psModeList
		return m, nil
	case "enter", "l":
		m.mode = psModeAttach
		m.attachDraft = ""
		return m, nil
	case "x":
		if s := m.selected(); s != nil && s.Status == ShellRunning {
			id := s.ID
			return m, func() tea.Msg { return PsKillMsg{ID: id} }
		}
	}
	return m, nil
}

func (m PsModel) updateAttach(kp tea.KeyPressMsg) (PsModel, tea.Cmd) {
	key := kp.String()
	// Only Esc detaches — printable keys (including q) go to the PTY.
	if key == "esc" || key == "escape" {
		m.mode = psModeList
		m.attachDraft = ""
		return m, nil
	}

	s := m.selected()
	if s == nil || s.Status != ShellRunning {
		switch key {
		case " ", "space", "h", "q":
			m.mode = psModeList
			m.attachDraft = ""
		}
		return m, nil
	}

	data := EncodePtyKey(key)
	if len(data) == 0 && kp.Text != "" {
		data = []byte(kp.Text)
	}
	if len(data) == 0 {
		return m, nil
	}

	m.attachDraft = updateAttachDraft(m.attachDraft, key, kp.Text)

	id := s.ID
	payload := append([]byte(nil), data...)
	return m, func() tea.Msg { return PsInputMsg{ID: id, Data: payload} }
}

// updateAttachDraft maintains a local-echo line so typing is visible even when
// PTY echo is delayed. Enter keeps the line (draft+"\n") until SetSessions
// sees it in session output — clearing immediately made the card look empty.
func updateAttachDraft(draft, key, text string) string {
	switch key {
	case "enter":
		return draft + "\n"
	case "backspace":
		return trimLastRune(draft)
	case "ctrl+c", "ctrl+d", "ctrl+z":
		return ""
	case "up", "down", "left", "right", "tab":
		return draft
	}
	if text != "" {
		return draft + text
	}
	if len(key) == 1 {
		return draft + key
	}
	return draft
}

func trimLastRune(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	return string(r[:len(r)-1])
}

func (m PsModel) viewPeek(th theme.Theme) string {
	s := m.selected()
	if s == nil {
		return kit.PickerEmptyPanel(th, "Shell Sessions", "No session selected.", "q close", m.width, m.height)
	}
	return m.viewSessionPanel(th, *s, false,
		kit.PickerMutedStyle(th).Render("enter: attach  space/esc: back  x: kill"))
}

func (m PsModel) viewAttach(th theme.Theme) string {
	s := m.selected()
	if s == nil {
		return kit.PickerEmptyPanel(th, "Shell Sessions", "No session selected.", "q close", m.width, m.height)
	}
	hints := "esc: detach  ctrl+c: SIGINT  (kill from list with x)"
	if s.Status != ShellRunning {
		hints = "esc: back to list"
	}
	return m.viewSessionPanel(th, *s, true, kit.PickerMutedStyle(th).Render(hints))
}

// viewSessionPanel keeps attach/peek in the same picker frame as the list.
func (m PsModel) viewSessionPanel(th theme.Theme, s ShellItem, withDraft bool, hints string) string {
	frame := kit.ComputePickerFrame(m.width, m.height)
	// title + blank + blank + hints ≈ 4 rows; card chrome (border/header/footer) ≈ 4.
	const panelChrome = 4
	const cardChrome = 4
	bodyH := max(6, frame.InnerH-panelChrome-cardChrome)
	cardW := frame.InnerW
	if cardW < 30 {
		cardW = 30
	}

	mode := "Peek"
	if withDraft {
		mode = "Attach"
	}
	var b strings.Builder
	b.WriteString(kit.PickerPanelTitle(th, fmt.Sprintf("%s %s · %s", mode, ShellTitle(s, 40), s.Status)))
	b.WriteString("\n\n")
	b.WriteString(m.sessionTerminalCard(th, s, withDraft, cardW, bodyH))
	b.WriteString("\n\n")
	b.WriteString(hints)

	return kit.RenderStyledPickerOverlay(b.String(), m.width, m.height, kit.PickerBorderStyle(th))
}

// sessionTerminalCard renders the chat terminal card sized for the /ps frame.
func (m PsModel) sessionTerminalCard(th theme.Theme, s ShellItem, withDraft bool, cardW, bodyH int) string {
	shell := s.Shell
	if shell == "" {
		shell = "sh"
	}
	out := s.Output
	if withDraft && s.Status == ShellRunning {
		out = mergeAttachDisplay(s.Output, m.attachDraft)
	}
	bodyW := cardW - 4 // inner width inside the card border
	if bodyW < 20 {
		bodyW = 20
	}
	body := strip.FormatTerminalBody(out, bodyH, bodyW)
	running := s.Status == ShellRunning
	failed := s.Status == ShellFailed || s.Status == ShellCancelled
	return strip.RenderTerminalCard(th, strip.TerminalCard{
		Shell:     shell,
		Command:   s.Command,
		Body:      body,
		Running:   running,
		ExitCode:  s.ExitCode,
		Failed:    failed,
		ErrMsg:    s.Error,
		Width:     cardW,
		ScrollPct: -1,
		Flush:     true,
	})
}

// mergeAttachDisplay combines PTY output with local echo without doubling chars
// when the PTY has already echoed the draft.
func mergeAttachDisplay(output, draft string) string {
	if draft == "" {
		return output + "█"
	}
	if attachDraftCaughtUp(output, draft) {
		return output + "█"
	}
	overlap := attachEchoOverlap(output, draft)
	return output + draft[overlap:] + "█"
}

func attachDraftCaughtUp(output, draft string) bool {
	if draft == "" {
		return true
	}
	out := normalizeAttachEcho(output)
	d := normalizeAttachEcho(draft)
	return d != "" && strings.HasSuffix(out, d)
}

// attachEchoOverlap returns how many leading bytes of draft are already at the
// end of output (so we only append the missing suffix).
func attachEchoOverlap(output, draft string) int {
	out := normalizeAttachEcho(output)
	d := normalizeAttachEcho(draft)
	maxN := len(d)
	if maxN > len(out) {
		maxN = len(out)
	}
	for n := maxN; n > 0; n-- {
		if strings.HasSuffix(out, d[:n]) {
			// Map overlap back to the original draft prefix length.
			// Since normalize only strips \r, lengths match for typical echo.
			return n
		}
	}
	return 0
}

func normalizeAttachEcho(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "")
}
