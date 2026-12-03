package kit

import (
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"charm.land/lipgloss/v2"
)

// Shared chrome for compact strips pinned above the composer (Queue, Running tasks).
// Analogous to picker_overlay.go for centered listing overlays.
const (
	pinnedStripPageSize = 3
	pinnedStripMinWidth = 40
)

// pinnedStripBorder returns the top-only border used by all pinned strips.
// Focused strips use BorderFocused so the active chrome region is obvious.
func pinnedStripBorder(th theme.Theme, focused bool) lipgloss.Style {
	t := th
	fg := t.Muted
	if focused {
		fg = t.BorderFocused
	}
	return lipgloss.NewStyle().
		Border(lipgloss.NormalBorder(), true, false, false, false).
		BorderForeground(lipgloss.Color(fg)).
		Padding(0, 1)
}
func pinnedStripTitle(th theme.Theme, title string, focused bool) string {
	t := th
	fg := t.Muted
	if focused {
		fg = t.Primary
	}
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(fg)).
		Bold(focused).
		Render(title)
}
func pinnedStripHint(th theme.Theme, hint string) string {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Muted)).
		Render(hint)
}

// PinnedStripMuted paints secondary text inside a pinned strip.
func PinnedStripMuted(th theme.Theme, text string) string {
	return lipgloss.NewStyle().
		Foreground(lipgloss.Color(th.Muted)).
		Render(text)
}
func pinnedStripWidth(w int) int {
	if w < pinnedStripMinWidth {
		return pinnedStripMinWidth
	}
	return w
}

// PinnedStripHeight returns rows for title + visible items + hint.
// When itemCount is 0 and showWhenEmpty is true, height stays at 3 so an empty
// placeholder still occupies space. Queue / Running tasks use showWhenEmpty=false
// in normal paths (auto-hide when idle).
func PinnedStripHeight(itemCount int, showWhenEmpty bool) int {
	if itemCount <= 0 {
		if showWhenEmpty {
			return 3
		}
		return 0
	}
	n := itemCount
	if n > pinnedStripPageSize {
		n = pinnedStripPageSize
	}
	return n + 2
}

// PinnedStripWindow returns a [start, end) window of up to pinnedStripPageSize
// items that sticks toward the bottom as the cursor advances (same feel as the
// original Task/Queue panels — not centered like VisibleWindow).
func PinnedStripWindow(cursor, total int) (start, end int) {
	if total <= 0 {
		return 0, 0
	}
	if total <= pinnedStripPageSize {
		return 0, total
	}
	start = 0
	if cursor >= pinnedStripPageSize {
		start = cursor - (pinnedStripPageSize - 1)
	}
	end = start + pinnedStripPageSize
	if end > total {
		end = total
		start = end - pinnedStripPageSize
	}
	return start, end
}

// PinnedCursorPrefix returns the leading marker for a strip row.
// When requireFocus is true (Queue), the cursor row shows "· " until focused.
func PinnedCursorPrefix(isCursor, focused, requireFocus bool) string {
	if !isCursor {
		return "  "
	}
	if requireFocus && !focused {
		return "· "
	}
	return "▶ "
}

// PinnedRowStyle styles the primary text of a strip row.
func PinnedRowStyle(th theme.Theme, isCursor, focused, requireFocus bool) lipgloss.Style {
	t := th
	s := lipgloss.NewStyle().Foreground(lipgloss.Color(t.Normal))
	if !isCursor {
		return s
	}
	if requireFocus && !focused {
		return s
	}
	return s.Bold(true).Foreground(lipgloss.Color(t.Primary))
}

// RenderPinnedStrip wraps title + body lines + hint in the shared strip border.
func RenderPinnedStrip(th theme.Theme, title, hint string, width int, bodyLines []string, focused bool) string {
	var b strings.Builder
	b.WriteString(pinnedStripTitle(th, title, focused))
	b.WriteString("\n")
	for _, line := range bodyLines {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteString(pinnedStripHint(th, hint))
	return pinnedStripBorder(th, focused).
		Width(pinnedStripWidth(width)).
		Render(strings.TrimRight(b.String(), "\n"))
}

// ClampPinnedCursor keeps cursor within [0, n) (or 0 when empty).
func ClampPinnedCursor(cursor, n int) int {
	if n <= 0 {
		return 0
	}
	if cursor >= n {
		return n - 1
	}
	if cursor < 0 {
		return 0
	}
	return cursor
}

// PinnedNavDelta maps strip navigation keys to a cursor delta.
func PinnedNavDelta(key string) (delta int, ok bool) {
	switch key {
	case "up", "k":
		return -1, true
	case "down", "j":
		return 1, true
	default:
		return 0, false
	}
}

// MovePinnedCursor applies delta and clamps to the list bounds.
func MovePinnedCursor(cursor, n, delta int) int {
	return ClampPinnedCursor(cursor+delta, n)
}
