package composer

import (
	"fmt"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/prompthistory"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// HistorySearchClosedMsg is emitted when reverse search is cancelled.
type HistorySearchClosedMsg struct{}

// HistorySearchSelectedMsg is emitted when the user accepts a match.
type HistorySearchSelectedMsg struct {
	Text string
}

// HistorySearchModel is a Ctrl+R reverse-i-search overlay over prompt history.
// Rendering uses the shared picker frame chrome (same as /mcp, /tasks, …).
type HistorySearchModel struct {
	all     []string
	matches []string
	query   string
	cursor  int
	draft   string
	width   int
	height  int
}

// NewHistorySearchModel creates a reverse-search overlay.
// entries must be newest-first; draft is restored on cancel.
func NewHistorySearchModel(entries []string, draft string) HistorySearchModel {
	m := HistorySearchModel{
		all:   append([]string(nil), entries...),
		draft: draft,
	}
	m.refresh()
	return m
}

// SetSize updates overlay dimensions.
func (m *HistorySearchModel) SetSize(w, h int) {
	m.width = w
	m.height = h
}

// Init satisfies tea.Model.
func (m HistorySearchModel) Init() tea.Cmd { return nil }

// Update handles reverse-search keys.
func (m HistorySearchModel) Update(msg tea.Msg) (HistorySearchModel, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch kp.String() {
	case "esc", "ctrl+c":
		return m, func() tea.Msg { return HistorySearchClosedMsg{} }
	case "enter":
		if len(m.matches) == 0 {
			return m, func() tea.Msg { return HistorySearchClosedMsg{} }
		}
		text := m.matches[m.cursor]
		return m, func() tea.Msg { return HistorySearchSelectedMsg{Text: text} }
	case "up", "ctrl+p":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "ctrl+n":
		if m.cursor+1 < len(m.matches) {
			m.cursor++
		}
	case "ctrl+r":
		// Cycle to next older match (bash-style).
		if len(m.matches) > 0 {
			m.cursor = (m.cursor + 1) % len(m.matches)
		}
	case "backspace":
		if m.query != "" {
			runes := []rune(m.query)
			m.query = string(runes[:len(runes)-1])
			m.refresh()
		}
	default:
		if len(kp.Text) == 0 {
			return m, nil
		}
		for _, r := range kp.Text {
			if unicode.IsControl(r) {
				return m, nil
			}
		}
		m.query += kp.Text
		m.refresh()
	}
	return m, nil
}

// View renders the reverse-search overlay with the shared picker chrome.
func (m HistorySearchModel) View(th theme.Theme) string {
	frame := kit.ComputePickerFrame(m.width, m.height)

	var b strings.Builder
	b.WriteString(kit.PickerPanelTitle(th, "Prompt history search"))
	b.WriteString("\n\n")
	queryStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Primary)).
		Bold(true)
	fmt.Fprintf(&b, "  %s%s\n\n",
		kit.PickerMutedStyle(th).Render("bck-i-search: "),
		queryStyle.Render(m.query),
	)

	if len(m.matches) == 0 {
		b.WriteString(kit.PickerMutedStyle(th).Render("No matches."))
	} else {
		// Single-line rows: reserve chrome for title, query, blank lines, hints.
		maxVisible := max(4, frame.InnerH-8)
		start, end := kit.VisibleWindow(m.cursor, len(m.matches), maxVisible)
		if start > 0 || end < len(m.matches) {
			fmt.Fprintf(&b, "%s\n\n", kit.PickerMutedStyle(th).Render(
				fmt.Sprintf("  %d–%d of %d", start+1, end, len(m.matches))))
		}
		descW := kit.PickerDescWidth(frame.InnerW)
		for i := start; i < end; i++ {
			line := kit.CompactPickerLine(historyLinePlain(m.matches[i]), descW)
			if i == m.cursor {
				b.WriteString(kit.PickerSelectedTitle(th).Render(line))
			} else {
				b.WriteString(kit.PickerNormalTitle(th).Render(line))
			}
			b.WriteByte('\n')
		}
	}

	b.WriteString("\n")
	b.WriteString(kit.PickerMutedStyle(th).Render("↑↓ navigate  ctrl+r cycle  enter accept  esc cancel"))

	return kit.RenderStyledPickerOverlay(b.String(), m.width, m.height, kit.PickerBorderStyle(th))
}

// Draft returns the original composer text to restore on cancel.
func (m HistorySearchModel) Draft() string { return m.draft }

func (m *HistorySearchModel) refresh() {
	m.matches = prompthistory.Search(m.all, m.query)
	if m.cursor >= len(m.matches) {
		m.cursor = len(m.matches) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

func historyLinePlain(s string) string {
	return strings.ReplaceAll(s, "\n", "↵ ")
}
