package overlay

// ChatHeight is the main transcript height after status, composer, pickers,
// pinned strips, and toast.
func ChatHeight(total, inputH, pickerH, panelH, toastH int) int {
	h := total - 1 - inputH - 1 - pickerH - panelH - toastH
	if h < 2 {
		return 2
	}
	return h
}
