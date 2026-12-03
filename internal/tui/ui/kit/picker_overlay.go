// Package kit holds shared picker overlay, inline autocomplete, and pinned-strip chrome.
package kit

import (
	"fmt"
	"io"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"charm.land/bubbles/v2/list"
	"charm.land/lipgloss/v2"
)

const (
	pickerTerminalMarginH  = 8 // 4 cells each side
	pickerTerminalMarginV  = 4 // 2 cells top/bottom
	pickerBorderWidthCost  = 2 // left + right border runes
	pickerPaddingWidth     = 4 // Padding(1, 2) → 2 cols each side
	pickerBorderHeightCost = 2
	pickerPaddingHeight    = 2
)

// PickerFrame holds fixed overlay dimensions derived from the terminal size.
// Every picker (/skills, /model, /mcp, /sessions, …) uses the same frame so
// padding and borders are visually identical.
type PickerFrame struct {
	BoxW   int // outer border width
	BoxH   int // outer border height
	InnerW int // content line width inside the border
	InnerH int // content line count inside the border
}

// ComputePickerFrame derives overlay box and inner sizes from the terminal.
func ComputePickerFrame(termW, termH int) PickerFrame {
	boxW := max(48, termW-pickerTerminalMarginH)
	boxH := max(20, termH-pickerTerminalMarginV)
	innerW := max(24, boxW-pickerBorderWidthCost-pickerPaddingWidth)
	innerH := max(8, boxH-pickerBorderHeightCost-pickerPaddingHeight)
	return PickerFrame{BoxW: boxW, BoxH: boxH, InnerW: innerW, InnerH: innerH}
}

// ApplyPickerListSize configures a bubbles list to fit the shared picker frame.
func ApplyPickerListSize(l *list.Model, termW, termH int) {
	frame := ComputePickerFrame(termW, termH)
	l.SetWidth(frame.InnerW)
	l.SetHeight(frame.InnerH)
}

// ApplyPickerListChrome paints the shared list title style for the active theme.
func ApplyPickerListChrome(l *list.Model, th theme.Theme) {
	l.Styles.Title = lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Primary)).
		Bold(true).
		PaddingLeft(2)
}

// RenderPickerOverlay wraps list content in the standard picker border.
func RenderPickerOverlay(th theme.Theme, content string, termW, termH int) string {
	return RenderStyledPickerOverlay(content, termW, termH, PickerBorderStyle(th))
}

// RenderStyledPickerOverlay wraps content in a bordered box with fixed size.
func RenderStyledPickerOverlay(content string, termW, termH int, border lipgloss.Style) string {
	frame := ComputePickerFrame(termW, termH)
	body := padPickerContent(content, frame.InnerH)
	return border.Width(frame.BoxW).Height(frame.BoxH).Render(body)
}

// PickerEmptyPanel renders a fixed-size empty state matching list picker chrome.
func PickerEmptyPanel(th theme.Theme, title, message, hints string, termW, termH int) string {
	frame := ComputePickerFrame(termW, termH)
	var b strings.Builder
	b.WriteString(PickerPanelTitle(th, title))
	b.WriteString("\n\n")
	b.WriteString(PickerMutedStyle(th).Render(message))
	if hints != "" {
		b.WriteString("\n\n")
		b.WriteString(PickerMutedStyle(th).Render(hints))
	}
	body := padPickerContent(b.String(), frame.InnerH)
	return PickerBorderStyle(th).Width(frame.BoxW).Height(frame.BoxH).Render(body)
}

// PickerPanelTitle renders the bold overlay heading used by empty and custom panels.
func PickerPanelTitle(th theme.Theme, title string) string {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color(th.Primary)).
		Render(title)
}
func padPickerContent(content string, lines int) string {
	if lines <= 0 {
		return content
	}
	split := strings.Split(content, "\n")
	if len(split) > lines {
		split = split[:lines]
	}
	for len(split) < lines {
		split = append(split, "")
	}
	return strings.Join(split, "\n")
}

// WritePickerRow renders a standard two-line picker item (title + description).
// Descriptions are truncated with an ellipsis — never wrapped — so pagination
// stays stable and the border is not pushed outward.
func WritePickerRow(th theme.Theme, w io.Writer, title, desc string, selected bool, innerW int) {
	desc = CompactPickerLine(desc, PickerDescWidth(innerW))
	if selected {
		_, _ = fmt.Fprintf(w, "%s\n%s",
			PickerSelectedTitle(th).Render(title),
			PickerSelectedDesc(th).Render(desc),
		)
		return
	}
	_, _ = fmt.Fprintf(w, "%s\n%s",
		PickerNormalTitle(th).Render(title),
		PickerNormalDesc(th).Render(desc),
	)
}

// PickerDescWidth returns the maximum visible width for a description line.
func PickerDescWidth(innerW int) int {
	// Account for left padding on description styles.
	return max(8, innerW-4)
}

// NewPickerList creates a list with the standard picker defaults.
func NewPickerList(items []list.Item, delegate list.ItemDelegate, title string) list.Model {
	frame := ComputePickerFrame(80, 24)
	l := list.New(items, delegate, frame.InnerW, frame.InnerH)
	l.Title = title
	l.Styles.Title = lipgloss.NewStyle().
		Foreground(lipgloss.Color(theme.CatppuccinMocha.Primary)).
		Bold(true).
		PaddingLeft(2)
	l.SetShowHelp(true)
	l.SetFilteringEnabled(true)
	return l
}

// VisibleWindow returns a [start, end) slice window centered around cursor.
func VisibleWindow(cursor, total, pageSize int) (start, end int) {
	if total <= 0 {
		return 0, 0
	}
	if pageSize <= 0 || pageSize >= total {
		return 0, total
	}
	start = cursor - pageSize/2
	if start < 0 {
		start = 0
	}
	end = start + pageSize
	if end > total {
		end = total
		start = end - pageSize
	}
	return start, end
}

// PickerMutedStyle is the secondary-text color for overlay chrome.
func PickerMutedStyle(th theme.Theme) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(th.Muted))
}
