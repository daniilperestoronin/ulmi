package status

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/kit"
)

// QueueEditMsg asks the App to load a queued message into the composer.
// The queue slot stays visible and is marked as editing until commit/cancel.
type QueueEditMsg struct {
	Index int
	Text  string
}

// QueueDeleteMsg asks the App to remove the queue item at Index.
type QueueDeleteMsg struct {
	Index int
}

// ChromeFocusDismissMsg leaves a pinned-strip focus (keys return to the composer).
type ChromeFocusDismissMsg struct{}

// QueueItem is one pending user message waiting for the agent to go idle.
type QueueItem struct {
	Text    string
	Editing bool // slot reserved while the composer edits this item
}

// QueuePanelModel is a compact pinned strip of queued follow-up messages.
type QueuePanelModel struct {
	items  []QueueItem
	width  int
	cursor int
	focus  bool
}

// NewQueuePanelModel creates an empty queue panel.
func NewQueuePanelModel() QueuePanelModel {
	return QueuePanelModel{}
}

// SetSize updates panel width.
func (m *QueuePanelModel) SetSize(w int) { m.width = w }

// SetFocus marks whether keyboard navigation is active.
func (m *QueuePanelModel) SetFocus(on bool) { m.focus = on }

// Focused reports whether the panel owns navigation keys.
func (m QueuePanelModel) Focused() bool { return m.focus }

// SetItems replaces the visible queue and clamps the cursor.
func (m *QueuePanelModel) SetItems(items []QueueItem) {
	m.items = items
	if len(m.items) == 0 {
		m.cursor = 0
		m.focus = false
		return
	}
	m.cursor = kit.ClampPinnedCursor(m.cursor, len(m.items))
}

// SetCursor selects the given index (clamped).
func (m *QueuePanelModel) SetCursor(i int) {
	m.cursor = kit.ClampPinnedCursor(i, len(m.items))
}

// Cursor returns the selected index.
func (m QueuePanelModel) Cursor() int { return m.cursor }

// Height returns rows occupied when visible (title + up to 3 items + hints).
func (m QueuePanelModel) Height() int {
	return kit.PinnedStripHeight(len(m.items), false)
}

// Update handles navigation inside the focused queue panel.
func (m QueuePanelModel) Update(msg tea.Msg) (QueuePanelModel, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok || len(m.items) == 0 {
		return m, nil
	}
	key := kp.String()
	if delta, ok := kit.PinnedNavDelta(key); ok {
		m.cursor = kit.MovePinnedCursor(m.cursor, len(m.items), delta)
		return m, nil
	}
	switch key {
	case "enter":
		idx := m.cursor
		if m.items[idx].Editing {
			// Already loaded into the composer — ignore re-edit.
			return m, nil
		}
		text := m.items[idx].Text
		return m, func() tea.Msg { return QueueEditMsg{Index: idx, Text: text} }
	case "d", "backspace", "x", "delete":
		idx := m.cursor
		return m, func() tea.Msg { return QueueDeleteMsg{Index: idx} }
	case "esc", "q":
		return m, func() tea.Msg { return ChromeFocusDismissMsg{} }
	}
	return m, nil
}

// HasEditing reports whether any visible row is the in-progress edit slot.
func (m QueuePanelModel) HasEditing() bool {
	for _, it := range m.items {
		if it.Editing {
			return true
		}
	}
	return false
}
func (m QueuePanelModel) hint() string {
	if m.focus {
		return "↑↓ navigate  enter edit  d delete  tab next  esc composer"
	}
	if m.HasEditing() {
		return "editing in composer  esc cancel  tab focus"
	}
	return "tab focus  ↑ edit last"
}

// View renders the compact queue strip via shared pinned-strip chrome.
func (m QueuePanelModel) View(th theme.Theme) string {
	if len(m.items) == 0 {
		return ""
	}
	const title = "Message queue"

	start, end := kit.PinnedStripWindow(m.cursor, len(m.items))
	body := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		sel := i == m.cursor
		item := m.items[i]
		var content string
		if item.Editing {
			preview := kit.CompactPickerLine(item.Text, 44)
			content = kit.PinnedStripMuted(th, "editing · ") +
				kit.PinnedRowStyle(th, sel, m.focus, true).Render(preview)
		} else {
			preview := kit.CompactPickerLine(item.Text, 56)
			content = kit.PinnedRowStyle(th, sel, m.focus, true).Render(preview)
		}
		line := fmt.Sprintf("%s%d. %s",
			kit.PinnedCursorPrefix(sel, m.focus, true),
			i+1,
			content,
		)
		body = append(body, line)
	}
	return kit.RenderPinnedStrip(th, title, m.hint(), m.width, body, m.focus)
}
