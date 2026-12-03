package kit

import "testing"

func TestPinnedStripWindow(t *testing.T) {
	tests := []struct {
		name               string
		cursor, total      int
		wantStart, wantEnd int
	}{
		{"empty", 0, 0, 0, 0},
		{"under page", 1, 2, 0, 2},
		{"exact page", 2, 3, 0, 3},
		{"scroll start", 3, 5, 1, 4},
		{"scroll end", 4, 5, 2, 5},
		{"cursor zero large", 0, 10, 0, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start, end := PinnedStripWindow(tt.cursor, tt.total)
			if start != tt.wantStart || end != tt.wantEnd {
				t.Fatalf("PinnedStripWindow(%d,%d)=(%d,%d), want (%d,%d)",
					tt.cursor, tt.total, start, end, tt.wantStart, tt.wantEnd)
			}
		})
	}
}

func TestPinnedStripHeight(t *testing.T) {
	if got := PinnedStripHeight(0, false); got != 0 {
		t.Fatalf("queue empty height = %d, want 0", got)
	}
	if got := PinnedStripHeight(0, true); got != 3 {
		t.Fatalf("tasks empty height = %d, want 3", got)
	}
	if got := PinnedStripHeight(1, false); got != 3 {
		t.Fatalf("one item height = %d, want 3", got)
	}
	if got := PinnedStripHeight(10, false); got != 5 {
		t.Fatalf("capped height = %d, want 5", got)
	}
}

func TestPinnedNavAndClamp(t *testing.T) {
	if c := ClampPinnedCursor(9, 3); c != 2 {
		t.Fatalf("clamp = %d, want 2", c)
	}
	if c := MovePinnedCursor(0, 3, -1); c != 0 {
		t.Fatalf("move up at top = %d, want 0", c)
	}
	if c := MovePinnedCursor(1, 3, 1); c != 2 {
		t.Fatalf("move down = %d, want 2", c)
	}
	if d, ok := PinnedNavDelta("k"); !ok || d != -1 {
		t.Fatalf("nav k = %d, %v", d, ok)
	}
	if _, ok := PinnedNavDelta("enter"); ok {
		t.Fatal("enter is not a nav key")
	}
}
