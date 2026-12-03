package taskmgr

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

// Enqueue starts a new job. Foreground jobs block until complete; background
// jobs return immediately and run in a goroutine.
func (m *Manager) Enqueue(ctx context.Context, req RunRequest) (*Job, error) {
	ctx, job, err := m.prepareEnqueue(ctx, req)
	if err != nil {
		return nil, err
	}
	m.registerJob(ctx, job)
	return m.startJob(ctx, job, req)
}

func (m *Manager) prepareEnqueue(ctx context.Context, req RunRequest) (context.Context, *Job, error) {
	if m.runner == nil {
		return ctx, nil, fmt.Errorf("taskmgr: no runner configured")
	}
	var err error
	ctx, err = m.bindCtx(ctx)
	if err != nil {
		return ctx, nil, err
	}
	if req.ID == "" {
		req.ID = session.NewID()
	}
	if req.ParentID == "" {
		req.ParentID = m.parentSession()
	}
	if req.ParentJobID == "" {
		req.ParentJobID = JobIDFromContext(ctx)
	}

	job := &Job{
		ID:           req.ID,
		Description:  req.Description,
		Agent:        req.Agent,
		Model:        req.Model,
		Prompt:       req.Prompt,
		Status:       StatusPending,
		Background:   req.Background,
		WorktreePath: req.WorktreePath,
		ParentID:     req.ParentID,
		ParentJobID:  req.ParentJobID,
		Depth:        req.Depth,
		HistoryJSON:  req.HistoryJSON,
	}
	m.seedResume(ctx, job, &req)
	return ctx, job, nil
}

func (m *Manager) registerJob(ctx context.Context, job *Job) {
	m.mu.Lock()
	m.jobs[job.ID] = job
	m.order = append(m.order, job.ID)
	m.mu.Unlock()
	m.persist(ctx, job)
}

func (m *Manager) startJob(ctx context.Context, job *Job, req RunRequest) (*Job, error) {
	if req.Background {
		// Detach from the parent tool/stream context: otherwise the job is
		// canceled as soon as the spawning tool call returns.
		runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx)) //nolint:gosec // G118: cancel is stored in m.cancels for later Abort
		m.mu.Lock()
		m.cancels[job.ID] = cancel
		m.mu.Unlock()
		go m.execute(runCtx, job, req)
		return job, nil
	}

	runCtx, cancel := context.WithCancel(ctx)
	m.mu.Lock()
	m.cancels[job.ID] = cancel
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.cancels, job.ID)
		m.mu.Unlock()
		cancel()
	}()

	if err := m.executeSync(runCtx, job, req); err != nil {
		return job, err
	}
	return job, nil
}

func (m *Manager) executeSync(ctx context.Context, job *Job, req RunRequest) error {
	release, err := m.acquireOrFail(ctx, job)
	if err != nil {
		return err
	}
	defer release()

	m.setStatus(ctx, job.ID, StatusRunning)
	m.emit(Event{Job: *job, Kind: "started"})

	steerCh, graceCh := m.armJobChannels(job.ID)
	defer m.clearSteer(job.ID)
	defer m.clearGrace(job.ID)

	tr := m.loadTranscript(job)
	m.appendTranscript(ctx, job.ID, tr, EntryUser, req.Prompt)
	runCtx := m.bindRunContext(ctx, job, tr, steerCh, graceCh)
	result, err := m.runner.Run(runCtx, req)
	return m.finalizeSync(ctx, job, result, err)
}

func (m *Manager) acquireOrFail(ctx context.Context, job *Job) (func(), error) {
	release, err := m.acquireThread(ctx)
	if err != nil {
		m.mu.Lock()
		if j := m.jobs[job.ID]; j != nil && !isTerminal(j.Status) {
			j.Status = StatusFailed
			j.Error = err.Error()
			j.FinishedAt = time.Now()
		}
		m.mu.Unlock()
		return nil, fmt.Errorf("taskmgr: acquire thread: %w", err)
	}
	return release, nil
}

func (m *Manager) armJobChannels(jobID string) (steerCh, graceCh chan string) {
	steerCh = make(chan string, 8)
	graceCh = make(chan string, 1)
	m.mu.Lock()
	m.steer[jobID] = steerCh
	m.grace[jobID] = graceCh
	m.mu.Unlock()
	return steerCh, graceCh
}

func (m *Manager) bindRunContext(ctx context.Context, job *Job, tr *Transcript, steerCh, graceCh chan string) context.Context {
	runCtx := WithJobID(ctx, job.ID)
	runCtx = logger.WithAttrs(runCtx, slog.String(logger.AttrJobID, job.ID))
	runCtx = WithProgress(runCtx, func(phase, detail string) {
		j := *job
		j.ProgressPhase = phase
		j.ProgressDetail = detail
		m.emit(Event{Job: j, Kind: "progress", Phase: phase, Detail: detail})
		m.appendTranscript(ctx, job.ID, tr, EntryProgress, phaseWithDetail(phase, detail))
	})
	runCtx = WithTranscript(runCtx, func(entry TranscriptEntry) {
		m.appendTranscriptEntry(ctx, job.ID, tr, entry)
	})
	runCtx = m.bindUsage(ctx, runCtx, job.ID)
	runCtx = WithSteerChannel(runCtx, steerCh)
	runCtx = WithGraceCancel(runCtx, graceCh)
	return WithHistory(runCtx, func(msgs []llm.Message) {
		raw, err := EncodeHistory(msgs)
		if err != nil {
			return
		}
		m.mu.Lock()
		if j := m.jobs[job.ID]; j != nil {
			j.HistoryJSON = raw
		}
		m.mu.Unlock()
	})
}

func (m *Manager) bindUsage(parent, runCtx context.Context, jobID string) context.Context {
	return WithUsage(runCtx, func(usage llm.Usage) {
		m.mu.Lock()
		var (
			total  int
			budget int
			over   bool
		)
		if j := m.jobs[jobID]; j != nil {
			j.InputTokens += usage.InputTokens + usage.CacheReadTokens
			j.OutputTokens += usage.OutputTokens
			total = j.InputTokens + j.OutputTokens
			budget = m.tokenBudget
			over = budget > 0 && total >= budget &&
				(j.Status == StatusRunning || j.Status == StatusPending)
		}
		m.mu.Unlock()
		if over {
			m.cancelWithError(parent, jobID, fmt.Sprintf(
				"token budget exceeded (%s/%s)", formatTokenCount(total), formatTokenCount(budget)))
		}
	})
}

func (m *Manager) finalizeSync(ctx context.Context, job *Job, result string, err error) error {
	m.mu.Lock()
	j := m.jobs[job.ID]
	if j == nil {
		m.mu.Unlock()
		return fmt.Errorf("taskmgr: job %s disappeared", job.ID)
	}
	kind, retErr := finalizeJobAfterRun(ctx, j, result, err)
	jobCopy := *j
	m.mu.Unlock()

	m.persist(ctx, &jobCopy)
	switch kind {
	case "cancelled":
		m.emit(Event{Job: jobCopy, Kind: "cancelled"})
	case "failed":
		m.emit(Event{Job: jobCopy, Kind: "failed", Error: jobCopy.Error})
	case "completed":
		m.emit(Event{Job: jobCopy, Kind: "completed", Result: result})
	}
	return retErr
}

// finalizeJobAfterRun records the terminal status. ctx cancellation (Abort)
// must not be overwritten as failed: Abort and Run can race after cancel().
func finalizeJobAfterRun(ctx context.Context, j *Job, result string, err error) (kind string, retErr error) {
	if j.Status == StatusCancelled {
		if err != nil {
			return "", err
		}
		return "", fmt.Errorf("cancelled")
	}
	j.FinishedAt = time.Now()
	if err != nil {
		if ctx.Err() != nil {
			j.Status = StatusCancelled
			if j.Error == "" {
				j.Error = err.Error()
			}
			return "cancelled", err
		}
		j.Status = StatusFailed
		j.Error = err.Error()
		return "failed", err
	}
	j.Status = StatusDone
	j.Result = result
	return "completed", nil
}

func (m *Manager) execute(ctx context.Context, job *Job, req RunRequest) {
	defer func() {
		m.mu.Lock()
		delete(m.cancels, job.ID)
		m.mu.Unlock()
	}()

	_ = m.executeSync(ctx, job, req)
}
