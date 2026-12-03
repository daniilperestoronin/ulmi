package agent_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

func TestTaskSteerTool_SteersRunningJob(t *testing.T) {
	r := newHoldRunner()
	mgr := taskmgr.New(r)
	job, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent: "explore", Prompt: "go", Background: true,
	})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	r.waitStarted(t)

	tool := agent.NewTaskSteerTool(mgr)
	raw, _ := json.Marshal(map[string]string{
		"job_id":  job.ID,
		"message": "focus on tests",
	})
	out, err := tool.Run(context.Background(), raw)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out == "" {
		t.Fatal("empty result")
	}
	r.release()
}

func TestTaskCancelTool_ParentageDenied(t *testing.T) {
	r := newHoldRunner()
	mgr := taskmgr.New(r)
	parent, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent: "explore", Prompt: "p", Background: true,
	})
	if err != nil {
		t.Fatalf("parent: %v", err)
	}
	r.waitStarted(t)

	childRunner := newHoldRunner()
	// Swap runner for nested enqueue via a second manager is awkward; instead
	// spawn child with ParentJobID=someone-else on the same manager.
	mgr2 := taskmgr.New(childRunner)
	other, err := mgr2.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent: "explore", Prompt: "o", Background: true, ParentJobID: "someone-else",
	})
	if err != nil {
		t.Fatalf("other: %v", err)
	}
	childRunner.waitStarted(t)

	// Parentage uses mgr.List(); inject the foreign job into mgr via cancel check
	// against mgr2 through a tool bound to mgr that only knows parent.
	_ = parent
	tool := agent.NewTaskCancelTool(mgr2)
	ctx := taskmgr.WithJobID(context.Background(), parent.ID)
	raw, _ := json.Marshal(map[string]string{"job_id": other.ID, "reason": "nope"})
	_, err = tool.Run(ctx, raw)
	if err == nil {
		t.Fatal("expected parentage error")
	}
	r.release()
	childRunner.release()
}

type holdRunner struct {
	once    sync.Once
	started chan struct{}
	proceed chan struct{}
}

func newHoldRunner() *holdRunner {
	return &holdRunner{
		started: make(chan struct{}),
		proceed: make(chan struct{}),
	}
}

func (r *holdRunner) waitStarted(t *testing.T) {
	t.Helper()
	select {
	case <-r.started:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for runner")
	}
}

func (r *holdRunner) release() {
	select {
	case <-r.proceed:
	default:
		close(r.proceed)
	}
}

func (r *holdRunner) Run(ctx context.Context, _ taskmgr.RunRequest) (string, error) {
	r.once.Do(func() { close(r.started) })
	select {
	case <-r.proceed:
		return "done", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}
