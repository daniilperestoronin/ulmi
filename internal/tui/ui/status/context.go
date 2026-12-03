// Package status is the status bar, toast, context overlay, and pinned queue/task strips.
package status

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

// ContextClosedMsg is emitted when the context panel is dismissed.
type ContextClosedMsg struct{}

// ContextSection is one category in the context-window breakdown.
type ContextSection struct {
	Label  string
	Tokens int
}

// ContextData contains estimated context-window usage for the overlay.
type ContextData struct {
	Model            string
	ContextWindow    int
	EstimatedTotal   int
	SessionTokens    int // cumulative provider-reported usage (may exceed window)
	AutoCompactAt    int // 0 = disabled
	MessageCount     int
	MaxOutput        int
	CacheReadTokens  int
	CacheWriteTokens int
	CacheHitRate     float64 // 0–1; cache-read / (fresh input + cache-read)
	Sections         []ContextSection
	CompactHint      string
}

// ContextModel renders the context-window breakdown overlay.
type ContextModel struct {
	data  ContextData
	width int
}

// NewContextModel creates a ContextModel pre-populated with usage data.
func NewContextModel(data ContextData) ContextModel {
	return ContextModel{data: data}
}

// SetSize updates the render width.
func (m *ContextModel) SetSize(w int) { m.width = w }

// Init satisfies tea.Model.
func (m ContextModel) Init() tea.Cmd { return nil }

// Update handles keyboard events. Esc or q dismisses the panel.
func (m ContextModel) Update(msg tea.Msg) (ContextModel, tea.Cmd) {
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "esc", "q":
			return m, func() tea.Msg { return ContextClosedMsg{} }
		}
	}
	return m, nil
}

// View renders the context overlay as a bordered box.
func (m ContextModel) View(th theme.Theme) string {
	d := m.data
	r := newDetailRows(th)
	r.line(detailsTitleStyle(th).Render("  Context Window"))
	r.line("")
	r.line(r.row("Model", d.Model, true))
	writeContextFill(r, d)
	writeContextMeta(r, d)
	writeContextBreakdown(r, d)
	writeContextCompact(r, d)
	r.line("")
	r.line(r.ls.Render("  esc / q  close"))
	return r.render(m.width)
}

func writeContextFill(r *detailRows, d ContextData) {
	used := d.EstimatedTotal
	limit := d.ContextWindow
	pct := 0
	if limit > 0 && used > 0 {
		pct = int(float64(used) / float64(limit) * 100)
		if pct > 100 {
			pct = 100
		}
	}
	if limit > 0 {
		r.line(r.row("Estimated fill", fmt.Sprintf("%s / %s (%d%%)",
			formatTokens(used), formatTokens(limit), pct), true))
		r.line("  " + renderContextBar(r.th, pct, 28))
		return
	}
	r.line(r.row("Estimated fill", formatTokens(used)+" (window unknown)", true))
}

func writeContextMeta(r *detailRows, d ContextData) {
	if d.SessionTokens > 0 {
		r.line(r.row("Session usage", formatTokens(d.SessionTokens)+" (provider)", false))
	}
	r.line(r.row("Messages", strconv.Itoa(d.MessageCount), false))
	if d.MaxOutput > 0 {
		r.line(r.row("Max output", formatTokens(d.MaxOutput), false))
	}
	writeContextCacheRows(d, r.line, r.row)
}

func writeContextBreakdown(r *detailRows, d ContextData) {
	if len(d.Sections) == 0 {
		return
	}
	r.line("")
	r.line(helpSectionStyle(r.th).Render("  Breakdown"))
	total := d.EstimatedTotal
	if total <= 0 {
		for _, s := range d.Sections {
			total += s.Tokens
		}
	}
	for _, s := range d.Sections {
		secPct := 0
		if total > 0 {
			secPct = int(float64(s.Tokens) / float64(total) * 100)
		}
		r.line(r.row(s.Label, fmt.Sprintf("%s (%d%%)", formatTokens(s.Tokens), secPct), false))
	}
}

func writeContextCompact(r *detailRows, d ContextData) {
	r.line("")
	if d.AutoCompactAt > 0 {
		r.line(r.row("Auto-compact", formatTokens(d.AutoCompactAt)+" tokens", false))
		headroom := d.AutoCompactAt - d.SessionTokens
		if headroom < 0 {
			headroom = 0
		}
		r.line(r.row("Headroom", formatTokens(headroom)+" to threshold", false))
	} else {
		r.line(r.row("Auto-compact", "off", false))
	}
	if d.CompactHint != "" {
		r.line("")
		r.line(r.ls.Render("  " + d.CompactHint))
	}
}
func renderContextBar(th theme.Theme, pct, width int) string {
	if width < 8 {
		width = 8
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := pct * width / 100
	if pct > 0 && filled == 0 {
		filled = 1
	}
	t := th
	fillColor := t.Success
	switch {
	case pct >= 90:
		fillColor = t.Error
	case pct >= 70:
		fillColor = t.Warning
	}
	fillStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(fillColor))
	emptyStyle := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Muted))
	bar := fillStyle.Render(strings.Repeat("█", filled)) +
		emptyStyle.Render(strings.Repeat("░", width-filled))
	return bar
}
func formatCacheHitPercent(rate float64) string {
	pct := int(rate*100 + 0.5)
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	return fmt.Sprintf("%d%%", pct)
}
func writeContextCacheRows(d ContextData, line func(string), row func(string, string, bool) string) {
	if d.CacheReadTokens == 0 && d.CacheWriteTokens == 0 {
		return
	}
	line(row("Cache hit rate", formatCacheHitPercent(d.CacheHitRate), false))
	if d.CacheReadTokens > 0 {
		line(row("Cache read", formatTokens(d.CacheReadTokens), false))
	}
	if d.CacheWriteTokens > 0 {
		line(row("Cache write", formatTokens(d.CacheWriteTokens), false))
	}
}
