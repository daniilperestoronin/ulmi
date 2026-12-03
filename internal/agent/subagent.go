package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/task"
)

// Runtime wires sub-agent execution with named agents, models, worktrees,
// grading, and background job tracking.
type Runtime struct {
	provider      llm.Provider
	model         string
	allTools      *tool.Registry
	llmReg        *llm.Registry
	catalog       *SubagentCatalog
	taskPolicy    *TaskPolicy
	defaultPrompt string
	maxLoops      int
	workspace     string
	parentSession string
	taskMgr       *taskmgr.Manager
	cfg           *config.Config
	askBridge     *permission.AskBridge
	sessionGrants *permission.SessionGrants
}

// RuntimeConfig holds dependencies for sub-agent execution.
type RuntimeConfig struct {
	Provider      llm.Provider
	Model         string
	AllTools      *tool.Registry
	LLMReg        *llm.Registry
	Catalog       *SubagentCatalog
	TaskPolicy    *TaskPolicy
	DefaultPrompt string
	MaxLoops      int
	Workspace     string
	ParentSession string
	TaskMgr       *taskmgr.Manager
	Cfg           *config.Config
	AskBridge     *permission.AskBridge
	SessionGrants *permission.SessionGrants
}

// NewRuntime creates a sub-agent runtime from the given configuration.
func NewRuntime(cfg RuntimeConfig) *Runtime {
	if cfg.MaxLoops <= 0 {
		cfg.MaxLoops = DefaultMaxLoops
	}
	if cfg.Workspace == "" {
		cwd, _ := os.Getwd()
		cfg.Workspace = cwd
	}
	return &Runtime{
		provider:      cfg.Provider,
		model:         cfg.Model,
		allTools:      cfg.AllTools,
		llmReg:        cfg.LLMReg,
		catalog:       cfg.Catalog,
		taskPolicy:    cfg.TaskPolicy,
		defaultPrompt: cfg.DefaultPrompt,
		maxLoops:      cfg.MaxLoops,
		workspace:     cfg.Workspace,
		parentSession: cfg.ParentSession,
		taskMgr:       cfg.TaskMgr,
		cfg:           cfg.Cfg,
		askBridge:     cfg.AskBridge,
		sessionGrants: cfg.SessionGrants,
	}
}

// SetTaskManager attaches the background job manager.
func (r *Runtime) SetTaskManager(m *taskmgr.Manager) {
	r.taskMgr = m
}

// SetSessionGrants shares Always-session allow patterns with the parent TUI.
func (r *Runtime) SetSessionGrants(g *permission.SessionGrants) {
	if r != nil {
		r.sessionGrants = g
	}
}

// TaskRequest is the full input for a sub-agent invocation.
type TaskRequest struct {
	Prompt      string
	Description string
	Agent       string
	Model       string
	Background  bool
	Wait        bool // when true, parent blocks on result (foreground)
	Worktree    bool
	Grade       bool
	Context     TaskContext
	Depth       int
	Children    []TaskRequest
	// Resume is an existing job ID to continue with preserved LLM history.
	Resume string
	// resumeHistory is encoded []llm.Message restored for Resume.
	resumeHistory string
}

func (req TaskRequest) resumeHistoryJSON() string { return req.resumeHistory }

// TaskContext is the structured handoff DTO. The canonical type lives on the
// task tool, which owns the JSON schema the model emits.
type TaskContext = task.TaskContext

// Run executes a sub-agent synchronously and returns the final answer.
func (r *Runtime) Run(ctx context.Context, req TaskRequest) (string, error) {
	if req.Resume != "" {
		if err := r.applyResume(ctx, &req); err != nil {
			return "", err
		}
	}
	r.applyTaskDefaults(&req)
	if r.taskMgr != nil {
		job, err := r.taskMgr.Enqueue(ctx, r.toRunRequest(req))
		if err != nil {
			return "", err
		}
		childIDs, childErr := r.enqueueChildTree(ctx, job.ID, req.Depth, req.Children)
		if req.Background {
			msg := fmt.Sprintf("Background sub-agent started (id: %s, agent: %s)", job.ID, job.Agent)
			if len(childIDs) > 0 {
				msg += fmt.Sprintf("; nested children: %s", strings.Join(childIDs, ", "))
			}
			if childErr != nil {
				msg += fmt.Sprintf(" (children error: %v)", childErr)
			}
			return msg, nil
		}
		if childErr != nil {
			return "", fmt.Errorf("subagent: enqueue children: %w", childErr)
		}
		if len(childIDs) > 0 {
			if err := r.taskMgr.WaitAll(ctx, childIDs); err != nil {
				return "", fmt.Errorf("subagent: wait children: %w", err)
			}
			summary := taskmgr.FormatChildrenSummary(r.taskMgr.List(), job.ID)
			if summary != "" {
				if job.Result != "" {
					return job.Result + "\n\n" + summary, nil
				}
				return summary, nil
			}
		}
		if job.Status == taskmgr.StatusFailed || job.Status == taskmgr.StatusCancelled {
			if job.Error != "" {
				return "", errors.New(job.Error)
			}
			return "", fmt.Errorf("subagent: task %s", job.Status)
		}
		return job.Result, nil
	}

	result, err := r.execute(ctx, req)
	if err != nil {
		return "", err
	}
	return result, nil
}

// enqueueChildTree materializes declarative children under parentJobID with
// correct ParentJobID and Depth so /tasks shows a real nesting tree.
//
//nolint:contextcheck // WithoutCancel detaches nested jobs from the parent tool call cancel
func (r *Runtime) enqueueChildTree(ctx context.Context, parentJobID string, parentDepth int, children []TaskRequest) ([]string, error) {
	if r.taskMgr == nil || len(children) == 0 {
		return nil, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx = context.WithoutCancel(ctx)

	var ids []string
	for i := range children {
		child := children[i]
		child.Depth = parentDepth + 1
		r.applyTaskDefaults(&child)
		rr := r.toRunRequest(child)
		rr.ParentJobID = parentJobID
		rr.Depth = child.Depth
		job, err := r.taskMgr.Enqueue(taskmgr.WithJobID(ctx, parentJobID), rr)
		if err != nil {
			return ids, fmt.Errorf("child %q: %w", child.Agent, err)
		}
		ids = append(ids, job.ID)
		nested, err := r.enqueueChildTree(ctx, job.ID, child.Depth, child.Children)
		if err != nil {
			return append(ids, nested...), err
		}
		ids = append(ids, nested...)
	}
	return ids, nil
}

// applyTaskDefaults promotes tasks to background unless the parent explicitly
// waits on the result.
func (r *Runtime) applyTaskDefaults(req *TaskRequest) {
	if req == nil {
		return
	}
	applyTaskDefaults(req)
	if req.Wait || req.Background {
		return
	}
	if req.Agent == "" || r.catalog == nil {
		return
	}
	if def, ok := r.catalog.Lookup(req.Agent); ok && def.Background {
		req.Background = true
	}
}

// applyTaskDefaults sets background by default.
// Foreground only when Wait is set. Grade/worktree always run in background.
func applyTaskDefaults(req *TaskRequest) {
	if req == nil {
		return
	}
	if req.Wait {
		req.Background = false
		return
	}
	req.Background = true
}

func (r *Runtime) toRunRequest(req TaskRequest) taskmgr.RunRequest {
	agentName := req.Agent
	if agentName == "" {
		agentName = "general"
	}
	model := r.resolveModel(req)
	return taskmgr.RunRequest{
		Description: req.Description,
		Agent:       agentName,
		Model:       model,
		Prompt:      r.buildPrompt(req),
		Background:  req.Background,
		Worktree:    req.Worktree,
		Grade:       req.Grade,
		Depth:       req.Depth,
		HistoryJSON: req.resumeHistoryJSON(),
		ResumeFrom:  req.Resume,
	}
}

// applyResume loads a terminal job and prepares req to continue it in the foreground.
func (r *Runtime) applyResume(ctx context.Context, req *TaskRequest) error {
	if req == nil || req.Resume == "" {
		return nil
	}
	src, err := r.loadResumeJob(ctx, req.Resume)
	if err != nil {
		return err
	}
	switch src.Status {
	case taskmgr.StatusDone, taskmgr.StatusFailed, taskmgr.StatusCancelled:
	default:
		return fmt.Errorf("subagent: cannot resume job %s with status %s", shortID(src.ID), src.Status)
	}
	if req.Agent == "" {
		req.Agent = src.Agent
	}
	if req.Model == "" {
		req.Model = src.Model
	}
	if req.Description == "" {
		req.Description = "resume " + shortID(src.ID)
	}
	req.Wait = true
	req.Background = false
	req.resumeHistory = src.HistoryJSON
	if req.resumeHistory == "" {
		raw, encErr := taskmgr.EncodeHistory(taskmgr.HistoryFromTranscript(src.Transcript))
		if encErr == nil {
			req.resumeHistory = raw
		}
	}
	return nil
}

func (r *Runtime) loadResumeJob(ctx context.Context, id string) (taskmgr.Job, error) {
	if r.taskMgr == nil {
		return taskmgr.Job{}, fmt.Errorf("subagent: task manager not configured")
	}
	j, err := r.taskMgr.ResolveID(ctx, id)
	if err != nil {
		return taskmgr.Job{}, fmt.Errorf("subagent: resume job: %w", err)
	}
	return j, nil
}

func shortID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// TaskRunnerFactory returns a task.RunnerFactory for the task tool.
func (r *Runtime) TaskRunnerFactory() task.RunnerFactory {
	return func(_ context.Context, depth int) (task.Runner, error) {
		return &depthRunner{runtime: r, depth: depth}, nil
	}
}

// TaskManagerRunner returns a taskmgr.Runner that delegates to this runtime.
func (r *Runtime) TaskManagerRunner() taskmgr.Runner {
	return taskmgrRunner{r: r}
}

type taskmgrRunner struct{ r *Runtime }

// Run implements taskmgr.Runner.
func (t taskmgrRunner) Run(ctx context.Context, req taskmgr.RunRequest) (string, error) {
	taskReq := TaskRequest{
		Prompt:        req.Prompt,
		Description:   req.Description,
		Agent:         req.Agent,
		Model:         req.Model,
		Background:    false,
		Worktree:      req.Worktree,
		Grade:         req.Grade,
		Depth:         req.Depth,
		Resume:        req.ResumeFrom,
		resumeHistory: req.HistoryJSON,
	}
	return t.r.execute(ctx, taskReq)
}

type depthRunner struct {
	runtime *Runtime
	depth   int
}

// Run implements task.Runner.
func (d *depthRunner) Run(ctx context.Context, prompt string) (string, error) {
	return d.runtime.execute(ctx, TaskRequest{Prompt: prompt, Depth: d.depth})
}
