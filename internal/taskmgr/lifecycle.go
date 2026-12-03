package taskmgr

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Steer sends a follow-up user message to a running job.
func (m *Manager) Steer(ctx context.Context, id, text string) error {
	var err error
	ctx, err = m.bindCtx(ctx)
	if err != nil {
		return err
	}
	text = stringsTrim(text)
	if text == "" {
		return fmt.Errorf("taskmgr: steer message is empty")
	}
	if err := m.checkParentage(ctx, id); err != nil {
		return err
	}

	m.mu.Lock()
	ch, ok := m.steer[id]
	j := m.jobs[id]
	if !ok || ch == nil {
		m.mu.Unlock()
		return fmt.Errorf("taskmgr: job %s is not steerable", id)
	}
	if j == nil || j.Status != StatusRunning {
		m.mu.Unlock()
		return fmt.Errorf("taskmgr: job %s is not running", id)
	}
	select {
	case ch <- text:
	default:
		m.mu.Unlock()
		return fmt.Errorf("taskmgr: steer queue full for job %s", id)
	}
	jobCopy := *j
	m.mu.Unlock()

	tr := m.loadTranscript(&jobCopy)
	m.appendTranscript(ctx, id, tr, EntryUser, text)
	return nil
}

// Cancel requests a graceful stop: the engine receives a <cancel> frame at the
// next turn boundary and should wrap up. After the grace window, Abort runs.
func (m *Manager) Cancel(ctx context.Context, id, reason string) error {
	var err error
	ctx, err = m.bindCtx(ctx)
	if err != nil {
		return err
	}
	if err := m.checkParentage(ctx, id); err != nil {
		return err
	}
	reason = stringsTrim(reason)
	m.mu.Lock()
	ch, ok := m.grace[id]
	j := m.jobs[id]
	graceSec := m.cancelGraceSec
	if !ok || ch == nil || j == nil || j.Status != StatusRunning {
		m.mu.Unlock()
		return fmt.Errorf("taskmgr: job %s is not cancellable", id)
	}
	select {
	case ch <- reason:
	default:
		// Already cancelling — still ensure grace Abort is armed.
	}
	jobCopy := *j
	m.mu.Unlock()

	if graceSec <= 0 {
		graceSec = DefaultCancelGrace
	}
	m.appendTranscript(ctx, id, m.loadTranscript(&jobCopy), EntryUser, FormatCancelFrame(reason))
	go m.armCancelGrace(context.WithoutCancel(ctx), id, time.Duration(graceSec)*time.Second) //nolint:gosec // G118: grace timer must outlive the request ctx
	return nil
}

// Abort hard-kills a running job by cancelling its context.
func (m *Manager) Abort(ctx context.Context, id string) bool {
	var err error
	ctx, err = m.bindCtx(ctx)
	if err != nil {
		return false
	}
	if err := m.checkParentage(ctx, id); err != nil {
		return false
	}
	return m.cancelWithError(ctx, id, "aborted")
}

// cancelWithError hard-cancels a job and records errMsg on the job.
// Status is written before cancel() so executeSync sees Cancelled and
// does not overwrite the reason with context.Canceled.
func (m *Manager) cancelWithError(ctx context.Context, id, errMsg string) bool {
	m.mu.Lock()
	cancel, ok := m.cancels[id]
	if !ok {
		m.mu.Unlock()
		return false
	}
	j, ok := m.jobs[id]
	if !ok {
		m.mu.Unlock()
		cancel()
		return true
	}
	if j.Status == StatusDone || j.Status == StatusFailed || j.Status == StatusCancelled {
		m.mu.Unlock()
		cancel()
		return true
	}
	j.Status = StatusCancelled
	if j.StartedAt.IsZero() {
		j.StartedAt = time.Now()
	}
	j.FinishedAt = time.Now()
	if errMsg == "" {
		errMsg = "cancelled"
	}
	j.Error = errMsg
	jobCopy := *j
	m.emit(Event{Job: jobCopy, Kind: "cancelled"})
	m.mu.Unlock()
	cancel()
	m.persist(ctx, &jobCopy)
	return true
}

func (m *Manager) clearSteer(id string) {
	m.mu.Lock()
	// Drop the map entry without closing: a concurrent Steer may still send,
	// and select+default does not protect against send on a closed channel.
	// The job engine exits via runCtx cancellation; the buffer is GC'd.
	delete(m.steer, id)
	m.mu.Unlock()
}

func (m *Manager) clearGrace(id string) {
	m.mu.Lock()
	delete(m.grace, id)
	m.mu.Unlock()
}

func (m *Manager) armCancelGrace(ctx context.Context, id string, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	<-timer.C
	j, ok := m.Get(id)
	if !ok || j.Status != StatusRunning {
		return
	}
	m.cancelWithError(ctx, id, "cancelled (grace timeout)")
}

func (m *Manager) checkParentage(ctx context.Context, targetID string) error {
	caller := JobIDFromContext(ctx)
	if caller == "" {
		return nil
	}
	jobs := m.List()
	if CanControlJob(jobs, caller, targetID) {
		return nil
	}
	return ParentageError(caller, targetID)
}

func (m *Manager) loadTranscript(job *Job) *Transcript {
	if job == nil || len(job.Transcript) == 0 {
		return NewTranscript()
	}
	tr := NewTranscript()
	tr.entries = append(tr.entries, job.Transcript...)
	return tr
}

func (m *Manager) appendTranscript(ctx context.Context, id string, tr *Transcript, kind EntryKind, text string) {
	if text == "" {
		return
	}
	entry := tr.Append(kind, text)
	m.syncTranscript(ctx, id, tr, entry)
}

func (m *Manager) appendTranscriptEntry(ctx context.Context, id string, tr *Transcript, entry TranscriptEntry) {
	if entry.Text == "" && entry.Body == "" {
		return
	}
	entry = tr.AppendEntry(entry)
	m.syncTranscript(ctx, id, tr, entry)
}

func (m *Manager) syncTranscript(ctx context.Context, id string, tr *Transcript, entry TranscriptEntry) {
	m.mu.Lock()
	j := m.jobs[id]
	if j != nil {
		j.Transcript = tr.Entries()
		jobCopy := *j
		m.mu.Unlock()
		m.persist(ctx, &jobCopy)
		m.emit(Event{Job: jobCopy, Kind: "live", Entry: entry})
		return
	}
	m.mu.Unlock()
}

func phaseWithDetail(phase, detail string) string {
	if detail == "" {
		return phase
	}
	return phase + " · " + detail
}

func stringsTrim(s string) string {
	return strings.TrimSpace(s)
}
