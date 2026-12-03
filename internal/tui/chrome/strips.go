package chrome

import tea "charm.land/bubbletea/v2"

// HandleStripKey routes navigation keys to the focused pinned strip.
// ok is true when the strip consumed the key (including unknown keys while
// a strip owns focus, which the composer must not see).
func (c *State) HandleStripKey(msg tea.Msg, key string) (cmd tea.Cmd, consumed, swallow bool) {
	if c == nil || c.Focus == FocusComposer {
		return nil, false, false
	}
	switch c.Focus {
	case FocusQueue:
		switch key {
		case "up", "down", "k", "j", "enter", "d", "backspace", "x", "delete", "esc", "q":
			newPanel, cmd := c.QueuePanel.Update(msg)
			c.QueuePanel = newPanel
			return cmd, true, false
		}
	case FocusTasks:
		switch key {
		case "up", "down", "k", "j", "enter", "esc", "q":
			newPanel, cmd := c.TaskPanel.Update(msg)
			c.TaskPanel = newPanel
			return cmd, true, false
		}
	}
	return nil, false, true
}
