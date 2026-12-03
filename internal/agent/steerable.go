package agent

import (
	"context"
	"fmt"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// SteerableRunner wraps an Engine to support follow-up user messages via the
// taskmgr steer channel. Steer is applied between engine turns (and drained
// after the initial prompt completes). The runner does not block waiting for
// future steer input — that would prevent jobs from reaching StatusDone.
type SteerableRunner struct {
	engine    *Engine
	workspace string
}

// NewSteerableRunner creates a runner that processes steer channel messages
// after the initial prompt completes.
func NewSteerableRunner(engine *Engine) *SteerableRunner {
	return &SteerableRunner{engine: engine}
}

// Run sends prompt then drains steer messages until the channel is closed.
func (s *SteerableRunner) Run(ctx context.Context, prompt string) (string, error) {
	if s == nil || s.engine == nil {
		return "", fmt.Errorf("steerable runner: no engine configured")
	}
	if s.workspace != "" {
		ctx = tool.WithWorkspace(ctx, s.workspace)
	}
	ctx = tool.EnsureReadTracker(ctx)

	result, err := s.engine.Send(ctx, prompt)
	if err != nil {
		return result, err
	}

	// Drain follow-ups / graceful cancel queued while the initial turn ran.
	// Non-blocking: return as soon as both queues are empty.
	for {
		if reason, ok := taskmgr.TryGraceCancel(ctx); ok {
			result, err = s.engine.Send(ctx, taskmgr.FormatCancelFrame(reason))
			if err != nil {
				return result, err
			}
			return result, nil
		}
		msg, ok := taskmgr.TrySteer(ctx)
		if !ok {
			return result, nil
		}
		result, err = s.engine.Send(ctx, msg)
		if err != nil {
			return result, err
		}
	}
}
