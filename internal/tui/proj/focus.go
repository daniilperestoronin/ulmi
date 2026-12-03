package proj

import (
	"context"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

const taskPanelMaxJobs = 8

// LookupFocusJob resolves a Session-view job by id, live manager, panel, or store.
func LookupFocusJob(ctx context.Context, id string, mgr *taskmgr.Manager, store session.Store, panel []ops.TaskItem) (ops.TaskItem, bool) {
	if id == "" {
		return ops.TaskItem{}, false
	}
	if mgr != nil {
		if j, ok := mgr.Get(id); ok {
			return TaskItemFromJob(j), true
		}
		if j, err := mgr.ResolveID(ctx, id); err == nil {
			return TaskItemFromJob(j), true
		}
	}
	for _, j := range panel {
		if j.ID == id || strings.HasPrefix(j.ID, id) {
			return j, true
		}
	}
	if j, err := ResolveJob(ctx, mgr, store, id); err == nil {
		return TaskItemFromJob(j), true
	}
	return ops.TaskItem{}, false
}

// FocusJobList is the Session breadcrumb list (live jobs, else the pinned panel).
func FocusJobList(mgr *taskmgr.Manager, panel []ops.TaskItem) []ops.TaskItem {
	if mgr != nil {
		return TaskItemsFromJobs(mgr.List())
	}
	return panel
}

// TaskPanelJobs is the pinned-strip snapshot (running/pending, capped).
func TaskPanelJobs(mgr *taskmgr.Manager) []ops.TaskItem {
	if mgr == nil {
		return nil
	}
	return FilterPanelJobs(TaskItemsFromJobs(mgr.List()), taskPanelMaxJobs)
}

// FilterPanelJobs returns only running/pending jobs (capped at maxN).
// Completed history lives in /tasks — the pinned strip is live monitoring only.
func FilterPanelJobs(all []ops.TaskItem, maxN int) []ops.TaskItem {
	if maxN <= 0 {
		maxN = taskPanelMaxJobs
	}
	out := make([]ops.TaskItem, 0, maxN)
	for _, j := range all {
		if j.Status != ops.TaskRunning && j.Status != ops.TaskPending {
			continue
		}
		out = append(out, j)
		if len(out) >= maxN {
			break
		}
	}
	return out
}

// TokenBudget is the manager budget, or zero when unconfigured.
func TokenBudget(mgr *taskmgr.Manager) int {
	if mgr == nil {
		return 0
	}
	return mgr.TokenBudget()
}

// ActiveCounts is running/queued sub-agents (nil-safe).
func ActiveCounts(mgr *taskmgr.Manager) (running, pending int) {
	if mgr == nil {
		return 0, 0
	}
	return mgr.ActiveCounts()
}

// ToolProgress is the status-bar label for an in-flight tool phase.
func ToolProgress(phase, detail string) string {
	if detail == "" {
		return phase
	}
	return phase + " · " + detail
}
