package strip

import (
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// QuestionSubmittedMsg is emitted when the user submits answers.
type QuestionSubmittedMsg struct {
	Answers []QuestionAnswer
}

// QuestionCanceledMsg is emitted when the user cancels the question dialog.
type QuestionCanceledMsg struct{}

// QuestionModel is an inline panel for structured agent questions.
type QuestionModel struct {
	questions []QuestionItem
	agent     string
	width     int

	qi       int // current question index
	oi       int // option index (last = Other)
	selected []map[int]bool
	other    []string
	typing   bool // editing Other free text
}

// NewQuestionModel creates a question dialog.
func NewQuestionModel(questions []QuestionItem, agent string, width int) QuestionModel {
	sel := make([]map[int]bool, len(questions))
	other := make([]string, len(questions))
	for i := range questions {
		sel[i] = map[int]bool{}
	}
	return QuestionModel{
		questions: questions,
		agent:     agent,
		width:     width,
		selected:  sel,
		other:     other,
	}
}

// SetWidth updates the overlay width.
func (m *QuestionModel) SetWidth(w int) { m.width = w }

// Init satisfies tea.Model.
func (m QuestionModel) Init() tea.Cmd { return nil }

// Update handles navigation and submit/cancel.
func (m QuestionModel) Update(msg tea.Msg) (QuestionModel, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	if m.typing {
		return m.updateOtherTyping(kp)
	}
	return m.updateNav(kp)
}

func (m QuestionModel) updateOtherTyping(kp tea.KeyPressMsg) (QuestionModel, tea.Cmd) {
	switch kp.String() {
	case "esc":
		m.typing = false
		return m, nil
	case "enter":
		m.typing = false
		if strings.TrimSpace(m.other[m.qi]) != "" {
			return m, m.submitCmd()
		}
		return m, nil
	case "backspace", "ctrl+h":
		m.other[m.qi] = trimLastRune(m.other[m.qi])
		return m, nil
	case "space":
		// Bubble Tea v2 reports space as "space", not " ".
		m.other[m.qi] += " "
		return m, nil
	default:
		if text := questionPrintableText(kp); text != "" {
			m.other[m.qi] += text
		}
		return m, nil
	}
}

func (m QuestionModel) updateNav(kp tea.KeyPressMsg) (QuestionModel, tea.Cmd) {
	key := kp.String()
	switch key {
	case "esc":
		return m, func() tea.Msg { return QuestionCanceledMsg{} }
	case "up":
		if m.oi > 0 {
			m.oi--
		}
	case "down":
		if m.oi < m.optionCount()-1 {
			m.oi++
		}
	case "enter":
		return m.enterNav()
	default:
		if m.isOtherFocused() {
			if key == " " || key == "space" {
				return m.beginOtherTyping(" ")
			}
			if text := questionPrintableText(kp); text != "" {
				return m.beginOtherTyping(text)
			}
		}
	}
	return m, nil
}

func (m QuestionModel) enterNav() (QuestionModel, tea.Cmd) {
	if m.isOtherFocused() {
		if strings.TrimSpace(m.other[m.qi]) != "" {
			return m, m.submitCmd()
		}
		m.typing = true
		return m, nil
	}
	if m.questions[m.qi].MultiSelect {
		return m.enterMulti()
	}
	m.toggleCurrent()
	if m.allAnswered() {
		return m, m.submitCmd()
	}
	if m.qi < len(m.questions)-1 {
		m.qi++
		m.oi = 0
	}
	return m, nil
}

// enterMulti: Enter toggles an option; Enter again on a selected option
// advances to the next question or submits when all are answered.
func (m QuestionModel) enterMulti() (QuestionModel, tea.Cmd) {
	if m.selected[m.qi][m.oi] {
		if m.qi < len(m.questions)-1 {
			m.qi++
			m.oi = 0
			return m, nil
		}
		if m.allAnswered() {
			return m, m.submitCmd()
		}
		return m, nil
	}
	m.toggleCurrent()
	return m, nil
}

func (m QuestionModel) beginOtherTyping(text string) (QuestionModel, tea.Cmd) {
	m.typing = true
	m.other[m.qi] += text
	return m, nil
}

func (m QuestionModel) optionCount() int {
	if m.qi < 0 || m.qi >= len(m.questions) {
		return 1
	}
	return len(m.questions[m.qi].Options) + 1 // + Other
}

func (m QuestionModel) isOtherFocused() bool {
	return m.oi == len(m.questions[m.qi].Options)
}

func (m *QuestionModel) toggleCurrent() {
	q := m.questions[m.qi]
	if m.isOtherFocused() {
		return
	}
	if q.MultiSelect {
		m.selected[m.qi][m.oi] = !m.selected[m.qi][m.oi]
		return
	}
	m.selected[m.qi] = map[int]bool{m.oi: true}
}

func (m QuestionModel) allAnswered() bool {
	for i := range m.questions {
		if strings.TrimSpace(m.other[i]) != "" {
			continue
		}
		if len(m.selected[i]) == 0 {
			return false
		}
	}
	return true
}

func (m QuestionModel) submitCmd() tea.Cmd {
	answers := make([]QuestionAnswer, len(m.questions))
	for i, q := range m.questions {
		var selected []string
		for idx := range q.Options {
			if m.selected[i][idx] {
				selected = append(selected, q.Options[idx].Label)
			}
		}
		answers[i] = QuestionAnswer{
			Selected: selected,
			Other:    strings.TrimSpace(m.other[i]),
		}
	}
	return func() tea.Msg { return QuestionSubmittedMsg{Answers: answers} }
}

func trimLastRune(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	return string(r[:len(r)-1])
}

// questionPrintableText returns printable runes from a key press (UTF-8 safe).
func questionPrintableText(kp tea.KeyPressMsg) string {
	if kp.Text == "" {
		return ""
	}
	for _, r := range kp.Text {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return kp.Text
}

// View renders the question panel.
func (m QuestionModel) View(th theme.Theme) string {
	w := m.width
	if w < 40 {
		w = 40
	}
	t := th
	title := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Accent)).Bold(true)
	muted := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
	focus := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Warning)).Bold(true)
	border := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(t.Accent)).
		Padding(1, 2).
		Width(w)

	var sb strings.Builder
	sb.WriteString(title.Render("?  Agent question"))
	if m.agent != "" {
		fmt.Fprintf(&sb, "  %s", muted.Render("from "+m.agent))
	}
	sb.WriteString("\n\n")

	for i, q := range m.questions {
		header := q.Header
		if header == "" {
			header = fmt.Sprintf("Question %d", i+1)
		}
		marker := " "
		if i == m.qi {
			marker = ">"
		}
		fmt.Fprintf(&sb, "%s %s\n", marker, focus.Render(header))
		sb.WriteString(q.Question + "\n")
		if i != m.qi {
			sb.WriteString("\n")
			continue
		}
		for j, opt := range q.Options {
			bullet := "( )"
			if m.selected[i][j] {
				bullet = "(•)"
			}
			line := fmt.Sprintf("  %s %s", bullet, opt.Label)
			if opt.Description != "" {
				line += muted.Render(" — " + opt.Description)
			}
			if j == m.oi && !m.typing {
				line = focus.Render(line)
			}
			sb.WriteString(line + "\n")
		}
		otherBullet := "( )"
		if strings.TrimSpace(m.other[i]) != "" {
			otherBullet = "(•)"
		}
		otherLine := fmt.Sprintf("  %s Other: %s", otherBullet, m.other[i])
		if m.isOtherFocused() {
			if m.typing {
				otherLine = focus.Render(otherLine + "▌")
			} else {
				otherLine = focus.Render(otherLine)
			}
		}
		sb.WriteString(otherLine + "\n\n")
	}

	sb.WriteString(muted.Render("↑↓ options · enter select/submit · esc cancel"))
	return border.Render(sb.String())
}
