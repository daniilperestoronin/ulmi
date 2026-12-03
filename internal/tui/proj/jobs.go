package proj

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

// ShortID truncates a job id for chat notices.
func ShortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// MergeGlobalJobs unions persisted subtasks with live jobs; live status wins.
func MergeGlobalJobs(stored, live []taskmgr.Job) []taskmgr.Job {
	byID := make(map[string]taskmgr.Job, len(stored)+len(live))
	for _, j := range stored {
		byID[j.ID] = j
	}
	for _, j := range live {
		byID[j.ID] = j
	}
	out := make([]taskmgr.Job, 0, len(byID))
	for _, j := range byID {
		out = append(out, j)
	}
	SortJobsByStartedDesc(out)
	return out
}

// CollectGlobalJobs unions persisted subtasks with live jobs for /agents.
func CollectGlobalJobs(ctx context.Context, store session.Store, live []taskmgr.Job) []taskmgr.Job {
	var stored []taskmgr.Job
	if st := session.AsSubtaskStore(store); st != nil {
		if all, err := st.ListAllSubtasks(ctx); err == nil {
			stored = JobsFromSubtasks(all)
		}
	}
	return MergeGlobalJobs(stored, live)
}

// LiveJobs is the current-session job list (nil-safe).
func LiveJobs(mgr *taskmgr.Manager) []taskmgr.Job {
	if mgr == nil {
		return nil
	}
	return mgr.List()
}

// ResolveJob finds a live or persisted job by id or unique prefix.
func ResolveJob(ctx context.Context, mgr *taskmgr.Manager, store session.Store, prefix string) (taskmgr.Job, error) {
	if mgr != nil {
		if j, err := mgr.ResolveID(ctx, prefix); err == nil {
			return j, nil
		}
	}
	st := session.AsSubtaskStore(store)
	if st == nil {
		return taskmgr.Job{}, fmt.Errorf("job %q not found", prefix)
	}
	all, err := st.ListAllSubtasks(ctx)
	if err != nil {
		return taskmgr.Job{}, err
	}
	return ResolveStoredJob(all, prefix)
}

// WriteSubtaskExport writes the markdown dump for /export-subtask.
func WriteSubtaskExport(job taskmgr.Job, now time.Time) (path string, err error) {
	path, data := SubtaskExport(job, now)
	return path, os.WriteFile(path, data, 0o644)
}

// SortJobsByStartedDesc orders jobs newest-first for the /agents board.
func SortJobsByStartedDesc(jobs []taskmgr.Job) {
	for i := 0; i < len(jobs); i++ {
		for j := i + 1; j < len(jobs); j++ {
			if jobs[j].StartedAt.After(jobs[i].StartedAt) {
				jobs[i], jobs[j] = jobs[j], jobs[i]
			}
		}
	}
}

// JobsFromSubtasks maps persisted subtasks onto live job values.
func JobsFromSubtasks(all []*session.Subtask) []taskmgr.Job {
	out := make([]taskmgr.Job, 0, len(all))
	for _, st := range all {
		if st == nil {
			continue
		}
		out = append(out, taskmgr.JobFromSubtask(st))
	}
	return out
}

// ResolveStoredJob finds a persisted subtask by id or unique prefix.
func ResolveStoredJob(all []*session.Subtask, prefix string) (taskmgr.Job, error) {
	lower := strings.ToLower(strings.TrimSpace(prefix))
	var matches []*session.Subtask
	for _, st := range all {
		if st == nil {
			continue
		}
		if st.ID == prefix || strings.HasPrefix(strings.ToLower(st.ID), lower) {
			matches = append(matches, st)
		}
	}
	if len(matches) == 0 {
		return taskmgr.Job{}, fmt.Errorf("job %q not found", prefix)
	}
	if len(matches) > 1 {
		return taskmgr.Job{}, fmt.Errorf("ambiguous id prefix %q (%d matches)", prefix, len(matches))
	}
	return taskmgr.JobFromSubtask(matches[0]), nil
}

// SubtaskExport writes a markdown dump path and contents for /export-subtask.
func SubtaskExport(job taskmgr.Job, now time.Time) (path string, data []byte) {
	st := taskmgr.JobToSubtask(job)
	data = session.ExportSubtaskMarkdown(st)
	name := fmt.Sprintf("ulmi-subtask-%s-%s.md", job.Agent, now.Format("20060102-150405"))
	return filepath.Join(".", name), data
}

// NextGroupModels is the wrap-around fallback order after current.
func NextGroupModels(models []string, current string) []string {
	if len(models) == 0 {
		return nil
	}
	currentIdx := -1
	for i, m := range models {
		if m == current {
			currentIdx = i
			break
		}
	}
	out := make([]string, 0, len(models)-1)
	for offset := 1; offset < len(models); offset++ {
		nextIdx := (currentIdx + offset) % len(models)
		out = append(out, models[nextIdx])
	}
	return out
}
