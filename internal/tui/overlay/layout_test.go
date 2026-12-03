package overlay

import "testing"

func TestPickerHeight_Slash(t *testing.T) {
	t.Parallel()
	o := New()
	if o.PickerHeight() != 0 {
		t.Fatal("empty overlay should have no picker height")
	}
	o.ShowSlashPicker = true
	o.SlashPicker.SetMatches(nil)
	_ = o.PickerHeight()
}

func TestRelayout_NilSafe(t *testing.T) {
	t.Parallel()
	var o *State
	o.Relayout(80, 24)
	if o.PickerHeight() != 0 {
		t.Fatal("nil overlay picker height")
	}
}

func TestChatHeight_Clamps(t *testing.T) {
	t.Parallel()
	if ChatHeight(24, 6, 0, 0, 0) < 2 {
		t.Fatal("chat height must stay at least 2")
	}
	if ChatHeight(10, 6, 0, 0, 0) != 2 {
		t.Fatal("tiny terminals clamp to 2")
	}
}
