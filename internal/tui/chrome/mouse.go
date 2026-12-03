package chrome

import tea "charm.land/bubbletea/v2"

// LeftClick returns the mouse coordinates of a left click or left release.
func LeftClick(msg tea.Msg, enabled bool) (x, y int, ok bool) {
	click, ok := msg.(tea.MouseClickMsg)
	if !ok {
		release, ok := msg.(tea.MouseReleaseMsg)
		if !ok {
			return 0, 0, false
		}
		click = tea.MouseClickMsg(release)
	}
	if !enabled || click.Button != tea.MouseLeft {
		return 0, 0, false
	}
	return click.X, click.Y, true
}
