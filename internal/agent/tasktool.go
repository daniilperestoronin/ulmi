package agent

import (
	"context"
	"encoding/json"

	"github.com/daniilperestoronin/ulmi/internal/tool/tools/task"
)

// taskExecutor adapts Runtime to task.Executor.
type taskExecutor struct {
	rt *Runtime
}

// Run implements task.Executor.
func (e taskExecutor) Run(ctx context.Context, depth int, req task.Request) (string, error) {
	return e.rt.Run(ctx, taskRequestFromTool(req, depth))
}

func taskRequestFromTool(req task.Request, depth int) TaskRequest {
	out := TaskRequest{
		Prompt:      req.Prompt,
		Description: req.Description,
		Agent:       req.Agent,
		Model:       req.Model,
		Background:  req.Background,
		Wait:        req.Wait,
		Worktree:    req.Worktree,
		Grade:       req.Grade,
		Resume:      req.Resume,
		Context:     req.Context,
		Depth:       depth,
	}
	// Batch is expanded into Children inside task.Tool.Run before this mapping.
	if len(req.Children) > 0 {
		out.Children = make([]TaskRequest, 0, len(req.Children))
		for _, c := range req.Children {
			out.Children = append(out.Children, taskRequestFromTool(c, depth+1))
		}
	}
	return out
}

// NewTaskTool creates a fully configured task tool for the given runtime.
func NewTaskTool(rt *Runtime) *task.Tool {
	var catalog *SubagentCatalog
	if rt != nil {
		catalog = rt.catalog
	}
	t := task.New(taskExecutor{rt: rt}).
		WithDescription(BuildTaskToolDescription(catalog)).
		WithSchema(json.RawMessage(BuildTaskToolSchema()))
	if rt != nil && rt.cfg != nil {
		t = t.WithMaxDepth(rt.cfg.AgentsMaxDepth())
	}
	return t
}
