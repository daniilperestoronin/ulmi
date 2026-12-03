package taskmgr

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/session"
)

func (m *Manager) setStatus(ctx context.Context, id string, status Status) {
	m.mu.Lock()
	var job *Job
	if j, ok := m.jobs[id]; ok {
		if isTerminal(j.Status) && !isTerminal(status) {
			job = j
		} else {
			j.Status = status
			if status == StatusRunning && j.StartedAt.IsZero() {
				j.StartedAt = time.Now()
			}
			job = j
		}
	}
	m.mu.Unlock()
	if job != nil {
		m.persist(ctx, job)
	}
}

func isTerminal(s Status) bool {
	return s == StatusDone || s == StatusFailed || s == StatusCancelled
}

func (m *Manager) emit(ev Event) {
	select {
	case m.events <- ev:
	default:
	}
}

func (m *Manager) persist(ctx context.Context, job *Job) {
	if m.subStore == nil || job == nil {
		return
	}
	var err error
	ctx, err = m.bindCtx(ctx)
	if err != nil {
		return
	}
	// WithoutCancel keeps terminal writes working when the stream context is canceled.
	_ = m.subStore.SaveSubtask(context.WithoutCancel(ctx), jobToSubtask(job))
}

// Get returns a job by ID.
func (m *Manager) Get(id string) (Job, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	j, ok := m.jobs[id]
	if !ok {
		return Job{}, false
	}
	return *j, true
}

// ResolveID finds a job by full ID or unique prefix (case-insensitive).
// Searches in-memory jobs first, then the subtask store when configured.
// Prefix must be at least 4 characters unless it uniquely matches a full ID.
func (m *Manager) ResolveID(ctx context.Context, prefix string) (Job, error) {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return Job{}, fmt.Errorf("taskmgr: empty job id")
	}
	lower := strings.ToLower(prefix)

	if j, ok := m.Get(prefix); ok {
		return j, nil
	}

	m.mu.RLock()
	var memMatches []Job
	for _, id := range m.order {
		j, ok := m.jobs[id]
		if !ok {
			continue
		}
		if strings.HasPrefix(strings.ToLower(j.ID), lower) {
			memMatches = append(memMatches, *j)
		}
	}
	store := m.subStore
	m.mu.RUnlock()

	if len(memMatches) == 1 {
		return memMatches[0], nil
	}
	if len(memMatches) > 1 {
		return Job{}, fmt.Errorf("taskmgr: ambiguous id prefix %q (%d matches)", prefix, len(memMatches))
	}
	if len(prefix) < 4 {
		return Job{}, fmt.Errorf("taskmgr: id prefix too short (need ≥4 chars or exact id)")
	}
	if store == nil {
		return Job{}, fmt.Errorf("taskmgr: job %q not found", prefix)
	}
	var err error
	ctx, err = m.bindCtx(ctx)
	if err != nil {
		return Job{}, err
	}
	all, err := store.ListAllSubtasks(ctx)
	if err != nil {
		return Job{}, fmt.Errorf("taskmgr: list subtasks: %w", err)
	}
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
		return Job{}, fmt.Errorf("taskmgr: job %q not found", prefix)
	}
	if len(matches) > 1 {
		return Job{}, fmt.Errorf("taskmgr: ambiguous id prefix %q (%d matches)", prefix, len(matches))
	}
	return subtaskToJob(matches[0]), nil
}

// List returns all jobs in creation order (newest last).
func (m *Manager) List() []Job {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Job, 0, len(m.order))
	for _, id := range m.order {
		if j, ok := m.jobs[id]; ok {
			out = append(out, *j)
		}
	}
	return out
}

// RunningCount returns the number of jobs with StatusRunning.
func (m *Manager) RunningCount() int {
	running, _ := m.ActiveCounts()
	return running
}

// ActiveCounts returns running and pending (queued) job counts.
func (m *Manager) ActiveCounts() (running, pending int) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, j := range m.jobs {
		switch j.Status {
		case StatusRunning:
			running++
		case StatusPending:
			pending++
		}
	}
	return running, pending
}

func formatTokenCount(n int) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	}
	if n >= 1000 {
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	}
	return strconv.Itoa(n)
}
