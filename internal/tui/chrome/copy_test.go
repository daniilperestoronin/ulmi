package chrome_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/chrome"
)

func TestPinnedViews_WindowHidesStrips(t *testing.T) {
	t.Parallel()
	got := chrome.PinnedViews(chrome.StripViews{
		HasWindow:     true,
		ShowTaskPanel: true,
		Task:          "tasks",
	})
	if got != nil {
		t.Fatalf("got %v, want nil while a window is open", got)
	}
}

func TestPinnedViews_ConfirmReplacesQueue(t *testing.T) {
	t.Parallel()
	got := chrome.PinnedViews(chrome.StripViews{
		ShowConfirm: true,
		Confirm:     "confirm",
		QueueLen:    1,
		Queue:       "queue",
	})
	if len(got) != 1 || got[0] != "confirm" {
		t.Fatalf("got %v", got)
	}
}

func TestToggleThinking(t *testing.T) {
	t.Parallel()
	next, notice := chrome.ToggleThinking(false)
	if !next || notice == "" {
		t.Fatalf("next=%v notice=%q", next, notice)
	}
}
