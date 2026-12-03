package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// NewTaskSteerTool creates a tool that steers a descendant sub-agent job.
func NewTaskSteerTool(mgr *taskmgr.Manager) tool.Tool {
	return &taskControlTool{
		name:        "task_steer",
		description: "Send a follow-up correction to a running descendant sub-agent. The job keeps working with the new instruction.",
		mgr:         mgr,
		mode:        controlSteer,
	}
}

// NewTaskCancelTool creates a tool that gracefully cancels a descendant job.
func NewTaskCancelTool(mgr *taskmgr.Manager) tool.Tool {
	return &taskControlTool{
		name:        "task_cancel",
		description: "Gracefully cancel a running descendant sub-agent. It wraps up with a short summary. Use abort:true for a hard kill.",
		mgr:         mgr,
		mode:        controlCancel,
	}
}

type controlMode int

const (
	controlSteer controlMode = iota
	controlCancel
)

type taskControlTool struct {
	name        string
	description string
	mgr         *taskmgr.Manager
	mode        controlMode
}

// Name implements tool.Tool.
func (t *taskControlTool) Name() string { return t.name }

// Description implements tool.Tool.
func (t *taskControlTool) Description() string { return t.description }

// Schema implements tool.Tool.
func (t *taskControlTool) Schema() json.RawMessage {
	if t.mode == controlSteer {
		return json.RawMessage(`{
			"type": "object",
			"additionalProperties": false,
			"required": ["job_id", "message"],
			"properties": {
				"job_id": {"type": "string", "minLength": 4, "description": "Target sub-agent job ID (or unique prefix)."},
				"message": {"type": "string", "minLength": 1, "description": "Steer / correction text."}
			}
		}`)
	}
	return json.RawMessage(`{
		"type": "object",
		"additionalProperties": false,
		"required": ["job_id"],
		"properties": {
			"job_id": {"type": "string", "minLength": 4, "description": "Target sub-agent job ID (or unique prefix)."},
			"reason": {"type": "string", "description": "Optional cancel reason."},
			"abort": {"type": "boolean", "description": "When true, hard-kill instead of graceful cancel."}
		}
	}`)
}

// Run implements tool.Tool.
func (t *taskControlTool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	if t.mgr == nil {
		return "", fmt.Errorf("%s: task manager not configured", t.name)
	}
	var p struct {
		JobID   string `json:"job_id"`
		Message string `json:"message"`
		Reason  string `json:"reason"`
		Abort   bool   `json:"abort"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("%s: parse params: %w", t.name, err)
	}
	p.JobID = strings.TrimSpace(p.JobID)
	if p.JobID == "" {
		return "", fmt.Errorf("%s: job_id is required", t.name)
	}
	job, err := t.mgr.ResolveID(ctx, p.JobID)
	if err != nil {
		return "", fmt.Errorf("%s: %w", t.name, err)
	}
	switch t.mode {
	case controlSteer:
		msg := strings.TrimSpace(p.Message)
		if msg == "" {
			return "", fmt.Errorf("%s: message is required", t.name)
		}
		if err := t.mgr.Steer(ctx, job.ID, msg); err != nil {
			return "", err
		}
		return fmt.Sprintf("Steered %s (%s)", job.Agent, shortJobID(job.ID)), nil
	default:
		if p.Abort {
			caller := taskmgr.JobIDFromContext(ctx)
			if !taskmgr.CanControlJob(t.mgr.List(), caller, job.ID) {
				return "", taskmgr.ParentageError(caller, job.ID)
			}
			if !t.mgr.Abort(ctx, job.ID) {
				return "", fmt.Errorf("%s: job %s is not abortable", t.name, shortJobID(job.ID))
			}
			return fmt.Sprintf("Aborted %s (%s)", job.Agent, shortJobID(job.ID)), nil
		}
		if err := t.mgr.Cancel(ctx, job.ID, p.Reason); err != nil {
			return "", err
		}
		return fmt.Sprintf("Cancel requested for %s (%s)", job.Agent, shortJobID(job.ID)), nil
	}
}

func shortJobID(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}
