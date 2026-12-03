package kit

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

const maxInlinePickerItems = 8

// InlinePickerItem is one row in the shared autocomplete dropdown used by
// slash commands, $skills, and @file mentions.
type InlinePickerItem struct {
	Label       string // e.g. "/help", "$go-testing", "📄 path/to/file"
	Description string // optional second column; empty for single-line rows
}

// InlinePicker is the shared inline autocomplete dropdown rendered above the
// input box. Parent App drives state transitions directly (no tea.Model).
type InlinePicker struct {
	items        []InlinePickerItem
	cursor       int
	width        int
	emptyMessage string // shown in the bordered box when items is empty
}

// NewInlinePicker creates an empty picker.
func NewInlinePicker() InlinePicker { return InlinePicker{} }

// SetSize updates the available terminal width.
func (p *InlinePicker) SetSize(w int) { p.width = w }

// SetEmptyMessage sets the placeholder shown when there are no selectable items.
// Pass "" to hide the picker entirely when empty.
func (p *InlinePicker) SetEmptyMessage(msg string) { p.emptyMessage = msg }

// SetItems replaces the visible items and resets the cursor.
func (p *InlinePicker) SetItems(items []InlinePickerItem) {
	p.items = items
	if p.cursor >= len(items) {
		p.cursor = 0
	}
}

// Cursor returns the highlighted index.
func (p InlinePicker) Cursor() int { return p.cursor }

// IsEmpty reports whether there are no selectable items.
func (p InlinePicker) IsEmpty() bool { return len(p.items) == 0 }

// MoveUp moves the selection one row up (wraps around).
func (p *InlinePicker) MoveUp() {
	if len(p.items) == 0 {
		return
	}
	p.cursor--
	if p.cursor < 0 {
		p.cursor = len(p.items) - 1
	}
}

// MoveDown moves the selection one row down (wraps around).
func (p *InlinePicker) MoveDown() {
	if len(p.items) == 0 {
		return
	}
	p.cursor = (p.cursor + 1) % len(p.items)
}

// Height returns terminal rows occupied by the picker, including the border.
// Must stay in sync with View() so App.relayout() can reserve the correct space.
func (p InlinePicker) Height() int {
	n := len(p.items)
	if n == 0 {
		if p.emptyMessage == "" {
			return 0
		}
		return 3 // one message line + top/bottom border
	}
	h := n
	if h > maxInlinePickerItems {
		h = maxInlinePickerItems
	}
	h += 2 // top/bottom border
	if n > maxInlinePickerItems {
		h++ // scroll indicator line ("1 / N")
	}
	return h
}

// View renders the picker as a bordered list.
func (p InlinePicker) View(th theme.Theme) string {
	if len(p.items) == 0 {
		if p.emptyMessage == "" {
			return ""
		}
		content := inlinePickerEmptyStyle(th).Render(p.emptyMessage)
		return inlinePickerBorderStyle(th).Width(inlinePickerBoxWidth(p.width)).Render(content)
	}

	total := len(p.items)
	start, end := VisibleWindow(p.cursor, total, maxInlinePickerItems)
	twoCol := inlinePickerTwoColumn(p.items)
	labelCol := inlineLabelColumnWidth(p.items)

	var rows []string
	for i := start; i < end; i++ {
		item := p.items[i]
		selected := i == p.cursor
		rows = append(rows, renderInlinePickerRow(th, item, selected, twoCol, labelCol, p.width))
	}

	content := strings.Join(rows, "\n")
	if total > maxInlinePickerItems {
		indicator := fmt.Sprintf("  %d / %d", p.cursor+1, total)
		content += "\n" + inlinePickerScrollStyle(th).Render(indicator)
	}

	return inlinePickerBorderStyle(th).Width(inlinePickerBoxWidth(p.width)).Render(content)
}
func inlinePickerTwoColumn(items []InlinePickerItem) bool {
	for _, it := range items {
		if it.Description != "" {
			return true
		}
	}
	return false
}
func renderInlinePickerRow(th theme.Theme, item InlinePickerItem, selected, twoCol bool, labelCol, termW int) string {
	if !twoCol || item.Description == "" {
		text := item.Label
		if selected {
			return inlinePickerSelectedTitle(th).Render(text)
		}
		return inlinePickerRowStyle(th).Render(text)
	}

	label := fmt.Sprintf("%-*s", labelCol, item.Label)
	desc := CompactPickerLine(item.Description, inlinePickerDescWidth(termW, labelCol))

	if selected {
		row := inlinePickerSelectedLabel(th).Render(label) + "  " + inlinePickerSelectedDesc(th).Render(desc)
		return inlinePickerSelectedTitle(th).Render(row)
	}
	row := inlinePickerLabel(th).Render(label) + "  " + inlinePickerDesc(th).Render(desc)
	return inlinePickerRowStyle(th).Render(row)
}
func inlineLabelColumnWidth(items []InlinePickerItem) int {
	width := 8
	for _, it := range items {
		if n := ANSIStringWidth(it.Label); n > width {
			width = n
		}
	}
	if width > 28 {
		width = 28
	}
	return width
}
func inlinePickerDescWidth(termW, labelCol int) int {
	boxW := inlinePickerBoxWidth(termW)
	// label + two spaces + padding
	budget := boxW - labelCol - 6
	return max(8, budget)
}
func inlinePickerBoxWidth(termW int) int {
	// Lipgloss v2 includes the border in Width, just like the composer.
	w := termW
	if w < 40 {
		w = 40
	}
	return w
}
func inlinePickerBorderStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color(th.Primary))
}
func inlinePickerRowStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().PaddingLeft(2).Foreground(lipgloss.Color(th.Normal))
}
func inlinePickerSelectedTitle(th theme.Theme) lipgloss.Style {
	t := th
	return lipgloss.NewStyle().PaddingLeft(1).
		Border(lipgloss.NormalBorder(), false, false, false, true).
		BorderForeground(lipgloss.Color(t.Primary))
}
func inlinePickerLabel(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Normal))
}
func inlinePickerSelectedLabel(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Primary)).Bold(true)
}
func inlinePickerDesc(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted))
}
func inlinePickerSelectedDesc(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Success))
}
func inlinePickerScrollStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted))
}
func inlinePickerEmptyStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().PaddingLeft(2).Foreground(lipgloss.Color(th.Muted))
}
