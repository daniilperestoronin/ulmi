package tui

import "testing"

func TestInterruptProcessGroup_ZeroPID(t *testing.T) {
	t.Parallel()
	interruptProcessGroup(0)
	interruptProcessGroup(-1)
}
