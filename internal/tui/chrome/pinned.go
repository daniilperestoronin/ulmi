package chrome

import (
	"charm.land/lipgloss/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/overlay"
)

// StripViews is pre-painted pinned strip content. Policy here does not
// take a theme: callers render widgets first.
type StripViews struct {
	HasWindow     bool
	ShowConfirm   bool
	ShowQuestion  bool
	ShowRetry     bool
	Confirm       string
	Question      string
	Retry         string
	QueueLen      int
	Queue         string
	ShowTaskPanel bool
	Task          string
}

// PinnedViews returns bottom strips above the composer (queue, then tasks).
// Confirm/retry replace other panels while open. While a full-screen window
// owns the screen, strips stay pending but are not painted.
func PinnedViews(in StripViews) []string {
	if in.HasWindow {
		return nil
	}
	switch {
	case in.ShowConfirm:
		return []string{in.Confirm}
	case in.ShowQuestion:
		return []string{in.Question}
	case in.ShowRetry:
		return []string{in.Retry}
	}
	var parts []string
	if in.QueueLen > 0 {
		parts = append(parts, in.Queue)
	}
	if in.ShowTaskPanel {
		parts = append(parts, in.Task)
	}
	return parts
}

// PinnedHeight is the vertical space taken by painted pinned strips.
func PinnedHeight(parts []string) int {
	h := 0
	for _, v := range parts {
		if v == "" {
			continue
		}
		h += lipgloss.Height(v)
	}
	return h
}

// PinnedFrom paints bottom strips from overlay and chrome widget state.
func PinnedFrom(o *overlay.State, c *State, queueLen int, th theme.Theme) []string {
	if o == nil || c == nil {
		return nil
	}
	return PinnedViews(StripViews{
		HasWindow:     o.HasWindow(),
		ShowConfirm:   o.ShowConfirm,
		ShowQuestion:  o.ShowQuestion,
		ShowRetry:     o.ShowRetry,
		Confirm:       o.ConfirmView.View(th),
		Question:      o.QuestionView.View(th),
		Retry:         o.RetryView.View(th),
		QueueLen:      queueLen,
		Queue:         c.QueuePanel.View(th),
		ShowTaskPanel: c.ShowTaskPanel,
		Task:          c.TaskPanel.View(th),
	})
}
