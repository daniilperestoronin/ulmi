package overlay

// BlocksFileOpen reports whether a click should not open a file card (a
// window or chat strip owns the screen).
func (o *State) BlocksFileOpen() bool {
	if o == nil {
		return false
	}
	return o.HasWindow() || o.ShowExitConfirm || o.ShowConfirm || o.ShowQuestion || o.ShowRetry
}

// BlocksChatScroll reports whether mouse-wheel / page keys should skip the
// main chat viewport (pickers or a window own those keys). Session view
// callers check focus separately.
func (o *State) BlocksChatScroll() bool {
	if o == nil {
		return false
	}
	if o.ShowSlashPicker || o.ShowDollarPicker || o.ShowAtPicker {
		return true
	}
	return o.HasWindow() || o.ShowExitConfirm
}
