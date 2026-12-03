package chrome

import (
	"time"

	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuichat "github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

const taskEventToastDur = 4 * time.Second

// TaskEventResult is chat/usage follow-up after applying a job event to chrome.
type TaskEventResult struct {
	Relayout bool
	Rollup   bool
	Job      ops.TaskItem
	Wave     []tuichat.SubagentLiveEntry
}

// TaskEventApply is chrome state ApplyTaskEvent needs besides the event itself.
type TaskEventApply struct {
	ShortID  string
	Width    int
	QueueLen int
	Jobs     []ops.TaskItem
	Budget   int
}

// ApplyTaskEvent updates the pinned strip, live cards, and toast for one job event.
func (c *State) ApplyTaskEvent(m *tuichat.ChatModel, ev ops.TaskEvent, apply TaskEventApply) TaskEventResult {
	plan := PlanTaskEvent(ev, apply.ShortID, c != nil && c.ShowTaskPanel)
	out := TaskEventResult{Relayout: plan.Relayout, Rollup: plan.Rollup, Job: ev.Job}
	if plan.OpenPanel && c != nil {
		c.ShowTaskPanel = true
		out.Relayout = true
	}
	if plan.TrackLive && m != nil {
		switch ev.Kind {
		case "started", "progress", "live", "completed", "failed", "cancelled":
			entry := proj.LiveEntryFromTaskEvent(ev)
			entry.TokenBudget = apply.Budget
			m.UpsertSubagentLive(entry)
		}
	}
	if plan.Toast && c != nil {
		c.ShowToast(plan.ToastText, plan.ToastKind, taskEventToastDur, apply.Width)
		if m != nil {
			if summary, entries, ok := m.MaybeSubagentBatchSummary(); ok {
				m.AddMessage("tool", summary)
				out.Wave = entries
			}
		}
	}
	if c != nil && c.ShowTaskPanel {
		c.SetTaskJobs(apply.Jobs, apply.Width, apply.QueueLen)
	}
	return out
}
