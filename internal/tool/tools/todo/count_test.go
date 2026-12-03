package todo

import (
	"testing"
)

func TestCountCompleted(t *testing.T) {
	t.Parallel()

	items := []Item{
		{ID: "1", Content: "a", Status: StatusCompleted},
		{ID: "2", Content: "b", Status: StatusPending},
		{ID: "3", Content: "c", Status: StatusCompleted},
		{ID: "4", Content: "d", Status: StatusCancelled},
	}
	if got := countCompleted(items); got != 2 {
		t.Errorf("countCompleted = %d, want 2", got)
	}
}
