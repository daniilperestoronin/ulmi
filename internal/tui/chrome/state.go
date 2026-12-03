// Package chrome owns pinned strips, toast, chrome focus, and the
// taskmgr listen loop. App holds *State and applies composer/layout
// chrome from Outcome; this package must not import parent tui. Tasks
// overlay open stays overlay; listen lives here.
package chrome

import (
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// Focus is which bottom-chrome region owns navigation keys.
// The composer is the default; pinned strips only receive keys when focused.
type Focus int

const (
	// FocusComposer is the default: the input box owns keys.
	FocusComposer Focus = iota
	// FocusQueue is the queued-messages strip.
	FocusQueue
	// FocusTasks is the pinned task panel.
	FocusTasks
)

// State holds bottom-chrome panels (queue, tasks, toast) so App copies
// alias one layout. App holds *State (never nil after New). Mutate
// fields through the pointer; do not replace a.chrome.
type State struct {
	ShowTaskPanel bool
	TaskPanel     status.TaskPanelModel
	QueuePanel    status.QueuePanelModel
	Focus         Focus
	Toast         status.ToastModel
	taskItems     []ops.TaskItem
	// TaskEvents / TaskListenOn are the app-lifetime listen loop around taskmgr.
	TaskEvents           <-chan tea.Msg
	TaskListenOn         bool
	PendingDesktopNotify string
	// TasksGlobal is /agents cross-session board vs /tasks current session.
	TasksGlobal bool
}

// New allocates empty chrome panels. New always uses this so App.chrome
// is never nil after construction.
func New() *State {
	return &State{
		TaskPanel:  status.NewTaskPanelModel(),
		QueuePanel: status.NewQueuePanelModel(),
	}
}

// HasPanels reports whether a queue strip or task panel is visible.
func (c *State) HasPanels(queueLen int) bool {
	return c != nil && (queueLen > 0 || c.ShowTaskPanel)
}

// SyncPanelFocus updates strip focused flags from Focus and visibility.
func (c *State) SyncPanelFocus(queueLen int) {
	if c == nil {
		return
	}
	c.QueuePanel.SetFocus(c.Focus == FocusQueue && queueLen > 0)
	c.TaskPanel.SetFocus(c.Focus == FocusTasks && c.ShowTaskPanel)
}

// NormalizeFocus falls back to the composer when the target strip is gone.
func (c *State) NormalizeFocus(f Focus, queueLen int) Focus {
	if c == nil {
		return FocusComposer
	}
	switch f {
	case FocusQueue:
		if queueLen == 0 {
			return FocusComposer
		}
	case FocusTasks:
		if !c.ShowTaskPanel {
			return FocusComposer
		}
	}
	return f
}

// FocusTargets returns visible chrome regions top-to-bottom, always
// ending with the composer.
func (c *State) FocusTargets(queueLen int) []Focus {
	var targets []Focus
	if queueLen > 0 {
		targets = append(targets, FocusQueue)
	}
	if c != nil && c.ShowTaskPanel {
		targets = append(targets, FocusTasks)
	}
	targets = append(targets, FocusComposer)
	return targets
}

// Cycle moves focus by dir (+1 / -1) among visible chrome targets.
func (c *State) Cycle(dir, queueLen int) Focus {
	targets := c.FocusTargets(queueLen)
	if len(targets) <= 1 {
		return FocusComposer
	}
	cur := len(targets) - 1
	if c != nil {
		for i, t := range targets {
			if t == c.Focus {
				cur = i
				break
			}
		}
	}
	next := (cur + dir) % len(targets)
	if next < 0 {
		next += len(targets)
	}
	return targets[next]
}

// TaskItems is the last pinned-strip job snapshot (full TaskItem DTOs for
// Session-focus lookup). The panel itself stores a slimmer PanelJob view.
func (c *State) TaskItems() []ops.TaskItem {
	if c == nil {
		return nil
	}
	return c.taskItems
}
