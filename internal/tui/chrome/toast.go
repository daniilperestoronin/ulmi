package chrome

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// SanitizeOSC strips control characters from a desktop-notification payload.
func SanitizeOSC(s string) string {
	s = strings.ReplaceAll(s, "\a", "")
	s = strings.ReplaceAll(s, "\033", "")
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 120 {
		s = s[:117] + "..."
	}
	return s
}

// TaskEventToast paints a completion toast for a background job event.
func TaskEventToast(agent, shortID, kind, err string) (text string, toast status.ToastKind) {
	text = status.FormatSubagentToast(agent, shortID, kind, err)
	switch kind {
	case "completed":
		return text, status.ToastSuccess
	case "failed":
		return text, status.ToastError
	default:
		return text, status.ToastInfo
	}
}

// UndoNotices are chat lines for an undo/redo result.
func UndoNotices(isRedo bool, result *snapshot.UndoResult, err error) []string {
	op := "undo"
	if isRedo {
		op = "redo"
	}
	if err != nil {
		if errors.Is(err, snapshot.ErrNothingToUndo) || errors.Is(err, snapshot.ErrNothingToRedo) {
			return []string{fmt.Sprintf("⚠  nothing to %s", op)}
		}
		return []string{fmt.Sprintf("⚠  %s: %v", op, err)}
	}
	if result == nil {
		return nil
	}
	label := "↩ undid"
	if isRedo {
		label = "↪ redid"
	}
	out := []string{fmt.Sprintf("%s %s %s", label, result.Entry.Op, result.Entry.Path)}
	if result.Diff != "" {
		out = append(out, result.Diff)
	}
	return out
}

// SetTaskJobs replaces pinned-strip jobs and auto-hides when idle.
func (c *State) SetTaskJobs(jobs []ops.TaskItem, width, queueLen int) {
	if c == nil {
		return
	}
	c.taskItems = jobs
	c.TaskPanel.SetJobs(panelJobs(jobs))
	c.TaskPanel.SetSize(width)
	c.HideIdleTaskPanel()
	c.SyncPanelFocus(queueLen)
}

func panelJobs(jobs []ops.TaskItem) []status.PanelJob {
	out := make([]status.PanelJob, len(jobs))
	for i, j := range jobs {
		out[i] = status.PanelJob{
			ID:             j.ID,
			Agent:          j.Agent,
			Status:         string(j.Status),
			Description:    j.Description,
			ProgressPhase:  j.ProgressPhase,
			ProgressDetail: j.ProgressDetail,
			LastStep:       ops.LastTranscriptStep(j.Transcript),
			InputTokens:    j.InputTokens,
			OutputTokens:   j.OutputTokens,
		}
	}
	return out
}

// HideIdleTaskPanel closes the pinned strip when no jobs remain.
func (c *State) HideIdleTaskPanel() {
	if c == nil || !c.ShowTaskPanel || len(c.TaskPanel.Jobs()) > 0 {
		return
	}
	c.ShowTaskPanel = false
	if c.Focus == FocusTasks {
		c.Focus = FocusComposer
		c.TaskPanel.SetFocus(false)
	}
}

// CloseTaskPanel hides the pinned strip and restores composer focus if needed.
func (c *State) CloseTaskPanel(queueLen int) (restoreComposer bool) {
	if c == nil || !c.ShowTaskPanel {
		return false
	}
	c.ShowTaskPanel = false
	if c.Focus == FocusTasks {
		c.Focus = FocusComposer
		c.TaskPanel.SetFocus(false)
		c.SyncPanelFocus(queueLen)
		return true
	}
	c.SyncPanelFocus(queueLen)
	return false
}

// ShowToast replaces the live toast and queues a desktop notification.
func (c *State) ShowToast(text string, kind status.ToastKind, d time.Duration, width int) {
	c.SetToast(text, kind, d, width)
	if c != nil {
		c.PendingDesktopNotify = text
	}
}

// TaskEventPlan is chrome derived from a background job event.
type TaskEventPlan struct {
	TrackLive bool
	OpenPanel bool
	Relayout  bool
	Rollup    bool
	Toast     bool
	ToastText string
	ToastKind status.ToastKind
}

// PlanTaskEvent maps a job event onto panel/toast chrome. shortID is the
// truncated job id used in the toast.
func PlanTaskEvent(ev ops.TaskEvent, shortID string, panelOpen bool) TaskEventPlan {
	p := TaskEventPlan{
		TrackLive: ev.Job.ParentJobID == "" && ev.Job.Background,
	}
	switch ev.Kind {
	case "started", "progress":
		if p.TrackLive && ev.Kind == "started" && !panelOpen {
			p.OpenPanel = true
			p.Relayout = true
		}
	case "completed", "failed", "cancelled":
		if ev.Kind == "completed" || ev.Kind == "failed" {
			p.Rollup = true
		}
		p.Toast = true
		p.ToastText, p.ToastKind = TaskEventToast(ev.Job.Agent, shortID, ev.Kind, ev.Error)
	}
	return p
}
