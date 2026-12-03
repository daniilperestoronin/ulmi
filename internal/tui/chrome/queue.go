package chrome

import (
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// QueueItemInput is one queued composer message for the pinned strip.
type QueueItemInput struct {
	Text    string
	Editing bool
}

// QueueItems paints queue snapshot rows. editIdx is used when editing is true.
func QueueItems(texts []string, editIdx int, editing bool) []status.QueueItem {
	items := make([]status.QueueItem, 0, len(texts))
	for i, text := range texts {
		items = append(items, status.QueueItem{
			Text:    text,
			Editing: editing && i == editIdx,
		})
	}
	return items
}

// RefreshQueue paints the pinned queue strip from a snapshot.
func (c *State) RefreshQueue(texts []string, editIdx int, editing bool, width, queueLen int) {
	if c == nil {
		return
	}
	items := QueueItems(texts, editIdx, editing)
	c.QueuePanel.SetItems(items)
	if editing {
		c.QueuePanel.SetCursor(editIdx)
	}
	c.QueuePanel.SetSize(width)
	if len(items) == 0 && c.Focus == FocusQueue {
		c.Focus = FocusComposer
	}
	c.SyncPanelFocus(queueLen)
}
