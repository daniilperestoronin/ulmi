package chrome_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/chrome"
)

func TestState_HasPanels(t *testing.T) {
	t.Parallel()
	var c chrome.State
	if c.HasPanels(0) {
		t.Fatal("empty chrome has no panels")
	}
	if !c.HasPanels(1) {
		t.Fatal("queue length must count as a panel")
	}
	c.ShowTaskPanel = true
	if !c.HasPanels(0) {
		t.Fatal("task panel must count")
	}
}

func TestState_Cycle_WrapsToComposer(t *testing.T) {
	t.Parallel()
	c := chrome.New()
	c.ShowTaskPanel = true
	c.Focus = chrome.FocusComposer
	got := c.Cycle(1, 1)
	if got != chrome.FocusQueue {
		t.Fatalf("cycle from composer = %v, want queue", got)
	}
	c.Focus = got
	got = c.Cycle(1, 1)
	if got != chrome.FocusTasks {
		t.Fatalf("cycle from queue = %v, want tasks", got)
	}
	c.Focus = got
	got = c.Cycle(1, 1)
	if got != chrome.FocusComposer {
		t.Fatalf("cycle from tasks = %v, want composer", got)
	}
}

func TestState_NormalizeFocus_EmptyQueue(t *testing.T) {
	t.Parallel()
	c := chrome.New()
	if c.NormalizeFocus(chrome.FocusQueue, 0) != chrome.FocusComposer {
		t.Fatal("empty queue must fall back to composer")
	}
}

func TestComposerFocused(t *testing.T) {
	t.Parallel()
	out := chrome.ComposerFocused()
	if !out.RestoreComposer {
		t.Fatal("ComposerFocused must restore the input")
	}
}
