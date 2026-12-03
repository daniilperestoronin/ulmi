package list

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// DetailsClosedMsg is emitted when the details panel is dismissed.
type DetailsClosedMsg struct{}

// DetailsData contains the session statistics shown in the details panel.
type DetailsData struct {
	Model            string
	Agent            string
	Tokens           int // total session tokens
	InputTokens      int
	OutputTokens     int
	CacheReadTokens  int
	CacheWriteTokens int
	Cost             float64
	ToolCalls        int
	LastTurnLine     string // compact last-turn usage, optional
	Note             string // e.g. "estimated at list rates"
}

// DetailsModel renders the session-statistics overlay.
type DetailsModel struct {
	data  DetailsData
	width int
}

func detailsTitleStyle(th theme.Theme) lipgloss.Style {
	t := th
	return lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(t.Normal)).Background(lipgloss.Color(t.StatusBarBg))
}
func detailsBoxStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Primary)).
		PaddingLeft(2).PaddingRight(2).PaddingTop(1).PaddingBottom(1)
}
func detailsLabelStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted))
}
func detailsValueStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Normal))
}
func detailsHighlightStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Primary)).Bold(true)
}

// NewDetailsModel creates a DetailsModel pre-populated with session data.
func NewDetailsModel(data DetailsData) DetailsModel {
	return DetailsModel{data: data}
}

// SetSize updates the render width.
func (m *DetailsModel) SetSize(w int) { m.width = w }

// Init satisfies tea.Model.
func (m DetailsModel) Init() tea.Cmd { return nil }

// Update handles keyboard events.  Esc or q dismisses the panel.
func (m DetailsModel) Update(msg tea.Msg) (DetailsModel, tea.Cmd) {
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "esc", "q":
			return m, func() tea.Msg { return DetailsClosedMsg{} }
		}
	}
	return m, nil
}

// View renders the details overlay as a bordered box.
func (m DetailsModel) View(th theme.Theme) string {
	d := m.data
	ls := detailsLabelStyle(th)
	vs := detailsValueStyle(th)
	hs := detailsHighlightStyle(th)

	row := func(label, value string, hi bool) string {
		lbl := ls.Render(fmt.Sprintf("  %-20s", label+":"))
		var val string
		if hi {
			val = hs.Render(value)
		} else {
			val = vs.Render(value)
		}
		return lbl + val
	}

	var sb strings.Builder
	line := func(s string) { sb.WriteString(s); sb.WriteByte('\n') }

	line(detailsTitleStyle(th).Render("  Session Details"))
	line("")
	line(row("Model", d.Model, true))
	line(row("Agent", d.Agent, false))
	line("")
	line(row("Input tokens", strconv.Itoa(d.InputTokens), false))
	line(row("Output tokens", strconv.Itoa(d.OutputTokens), false))
	if d.CacheReadTokens > 0 {
		line(row("Cache read", strconv.Itoa(d.CacheReadTokens), false))
	}
	if d.CacheWriteTokens > 0 {
		line(row("Cache write", strconv.Itoa(d.CacheWriteTokens), false))
	}
	line(row("Total tokens", formatTokens(d.Tokens), true))
	if d.Cost > 0 {
		line(row("Cost", fmt.Sprintf("$%.6f", d.Cost), false))
	}
	if d.LastTurnLine != "" {
		line("")
		line(row("Last turn", d.LastTurnLine, false))
	}
	line("")
	line(row("Tool calls", strconv.Itoa(d.ToolCalls), false))
	if d.Note != "" {
		line("")
		line(ls.Render("  " + d.Note))
	}
	line("")
	line(ls.Render("  esc / q  close"))

	w := m.width - 8
	if w < 42 {
		w = 42
	}
	return detailsBoxStyle(th).Width(w).Render(sb.String())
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
