// Package taskmgr tracks foreground and background sub-agent jobs.
package taskmgr

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

// Status is the lifecycle state of a sub-agent job.
type Status string

// Sub-agent job lifecycle states.
const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusDone      Status = "done"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
)

// ErrNilContext is returned when an I/O or cancel method receives a nil context.
var ErrNilContext = errors.New("taskmgr: nil context")

// Job describes a single sub-agent execution.
type Job struct {
	ID             string
	Description    string
	Agent          string
	Model          string
	Prompt         string
	Status         Status
	Background     bool
	StartedAt      time.Time
	FinishedAt     time.Time
	Result         string
	Error          string
	SessionID      string
	WorktreePath   string
	ParentID       string // parent chat session ID
	ParentJobID    string // parent sub-agent job ID (empty for top-level)
	Depth          int    // nesting level at spawn (0 for root→subagent)
	InputTokens    int
	OutputTokens   int
	ProgressPhase  string
	ProgressDetail string
	Transcript     []TranscriptEntry
	HistoryJSON    string // full []llm.Message for resume
}

// RunRequest carries everything needed to execute a sub-agent job.
type RunRequest struct {
	ID           string
	Description  string
	Agent        string
	Model        string
	Prompt       string
	Background   bool
	WorktreePath string
	ParentID     string
	ParentJobID  string
	Worktree     bool
	Grade        bool
	// Depth is the nesting level at spawn time (0 for root→subagent).
	// The running job's tool context uses Depth+1 so nested task calls see it.
	Depth int
	// HistoryJSON restores Engine history when resuming a prior job.
	HistoryJSON string
	// ResumeFrom is the source job ID when this run continues a prior job.
	ResumeFrom string
}

// Runner executes a sub-agent prompt and returns the final answer.
type Runner interface {
	Run(ctx context.Context, req RunRequest) (result string, err error)
}

// Event is emitted when a job changes state.
type Event struct {
	Job    Job
	Kind   string // "started", "progress", "live", "completed", "failed", "cancelled"
	Result string
	Error  string
	Phase  string
	Detail string
	Entry  TranscriptEntry
}

// Manager tracks active and completed sub-agent jobs.
// Snapshot accessors (Get, List, Events) stay ctx-free because they do not
// I/O or cancel. Methods that persist or cancel take a non-nil ctx first.
type Manager struct {
	mu              sync.RWMutex
	jobs            map[string]*Job
	order           []string
	runner          Runner
	events          chan Event
	cancels         map[string]context.CancelFunc
	subStore        session.SubtaskStore
	parentSessionID string
	steer           map[string]chan string
	grace           map[string]chan string // graceful cancel reasons (buffer 1)
	tokenBudget     int                    // per-job input+output token limit; 0 = unlimited
	cancelGraceSec  int                    // Abort after graceful Cancel; 0 = DefaultCancelGrace
	maxThreads      int                    // max concurrent running jobs; 0 = unlimited
	threadSem       chan struct{}          // capacity == maxThreads when limited
	logAttrs        []slog.Attr
}

// New creates a job manager backed by the given runner.
func New(runner Runner) *Manager {
	return &Manager{
		jobs:    make(map[string]*Job),
		cancels: make(map[string]context.CancelFunc),
		steer:   make(map[string]chan string),
		grace:   make(map[string]chan string),
		runner:  runner,
		events:  make(chan Event, 256),
	}
}

// SetLogAttrs replaces correlation attributes mixed onto I/O method
// contexts via logger.WithAttrs. Callers must still pass a non-nil ctx;
// these attrs are not a stored Context.
func (m *Manager) SetLogAttrs(attrs ...slog.Attr) {
	m.mu.Lock()
	m.logAttrs = slices.Clone(attrs)
	m.mu.Unlock()
}

func (m *Manager) bindCtx(ctx context.Context) (context.Context, error) {
	if ctx == nil {
		return nil, ErrNilContext
	}
	m.mu.RLock()
	attrs := slices.Clone(m.logAttrs)
	m.mu.RUnlock()
	if len(attrs) == 0 {
		return ctx, nil
	}
	return logger.WithAttrs(ctx, attrs...), nil
}

// SetSubtaskStore attaches optional persistence for sub-agent sessions.
func (m *Manager) SetSubtaskStore(store session.SubtaskStore) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.subStore = store
}

// seedResume copies transcript/history from ResumeFrom onto a new job so the
// Session view shows prior work while the engine continues with HistoryJSON.
func (m *Manager) seedResume(ctx context.Context, job *Job, req *RunRequest) {
	if m == nil || job == nil || req == nil || req.ResumeFrom == "" {
		return
	}
	src, err := m.ResolveID(ctx, req.ResumeFrom)
	if err != nil {
		return
	}
	if len(job.Transcript) == 0 && len(src.Transcript) > 0 {
		job.Transcript = slices.Clone(src.Transcript)
	}
	if req.HistoryJSON == "" {
		if src.HistoryJSON != "" {
			req.HistoryJSON = src.HistoryJSON
			job.HistoryJSON = src.HistoryJSON
		} else if raw, encErr := EncodeHistory(HistoryFromTranscript(src.Transcript)); encErr == nil {
			req.HistoryJSON = raw
			job.HistoryJSON = raw
		}
	}
}

// SetTokenBudget sets the per-job token budget (input+output). When exceeded,
// the job is hard-cancelled with a budget error. Zero disables the limit.
func (m *Manager) SetTokenBudget(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n < 0 {
		n = 0
	}
	m.tokenBudget = n
}

// TokenBudget returns the configured per-job token budget (0 = unlimited).
func (m *Manager) TokenBudget() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.tokenBudget
}

// SetMaxThreads caps how many jobs may execute concurrently (batch fan-out).
// Zero disables the limit. Safe to call before jobs are enqueued.
func (m *Manager) SetMaxThreads(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n < 0 {
		n = 0
	}
	m.maxThreads = n
	if n > 0 {
		m.threadSem = make(chan struct{}, n)
	} else {
		m.threadSem = nil
	}
}

// MaxThreads returns the concurrency cap (0 = unlimited).
func (m *Manager) MaxThreads() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.maxThreads
}

func (m *Manager) acquireThread(ctx context.Context) (func(), error) {
	m.mu.RLock()
	sem := m.threadSem
	m.mu.RUnlock()
	if sem == nil {
		return func() {}, nil
	}
	select {
	case sem <- struct{}{}:
		return func() { <-sem }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// CreateShellParent registers a completed parent job used only for /tasks tree
// grouping (no runner invocation). Children should set ParentJobID to the
// returned ID.
func (m *Manager) CreateShellParent(ctx context.Context, req RunRequest) (*Job, error) {
	var err error
	ctx, err = m.bindCtx(ctx)
	if err != nil {
		return nil, err
	}
	if req.ID == "" {
		req.ID = session.NewID()
	}
	if req.ParentID == "" {
		req.ParentID = m.parentSession()
	}
	now := time.Now()
	job := &Job{
		ID:          req.ID,
		Description: req.Description,
		Agent:       req.Agent,
		Model:       req.Model,
		Prompt:      req.Prompt,
		Status:      StatusDone,
		Background:  true,
		ParentID:    req.ParentID,
		ParentJobID: req.ParentJobID,
		Depth:       req.Depth,
		StartedAt:   now,
		FinishedAt:  now,
		Result:      req.Prompt,
	}
	if job.Description == "" {
		job.Description = "batch"
	}
	if job.Agent == "" {
		job.Agent = "batch"
	}
	m.mu.Lock()
	m.jobs[job.ID] = job
	m.order = append(m.order, job.ID)
	m.mu.Unlock()
	m.persist(ctx, job)
	m.emit(Event{Job: *job, Kind: "completed", Result: job.Result})
	return job, nil
}

// SetCancelGrace sets how long graceful Cancel waits before Abort.
// Non-positive values use DefaultCancelGrace.
func (m *Manager) SetCancelGrace(sec int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cancelGraceSec = sec
}

// SetParentSession sets the parent chat session ID used for persistence and
// filtering /tasks. Call when the TUI session ID is assigned or resumed.
func (m *Manager) SetParentSession(parentID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.parentSessionID = parentID
}

func (m *Manager) parentSession() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.parentSessionID
}

// SyncSession replaces in-memory jobs with persisted subtasks for parentID.
// Pass an empty parentID to clear the dashboard (e.g. after /new).
func (m *Manager) SyncSession(ctx context.Context, parentID string) error {
	var err error
	ctx, err = m.bindCtx(ctx)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.parentSessionID = parentID
	m.jobs = make(map[string]*Job)
	m.order = nil
	store := m.subStore
	m.mu.Unlock()

	if store == nil || parentID == "" {
		return nil
	}

	subtasks, err := store.ListSubtasks(ctx, parentID)
	if err != nil {
		return fmt.Errorf("taskmgr: list subtasks: %w", err)
	}

	persistCtx := context.WithoutCancel(ctx)
	for _, st := range subtasks {
		if st.ParentID == "" {
			st.ParentID = parentID
			_ = store.SaveSubtask(persistCtx, st)
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	for _, st := range subtasks {
		job := subtaskToJob(st)
		j := job
		m.jobs[job.ID] = &j
		m.order = append(m.order, job.ID)
	}
	return nil
}

// Events returns the channel that receives job lifecycle events.
func (m *Manager) Events() <-chan Event {
	return m.events
}
