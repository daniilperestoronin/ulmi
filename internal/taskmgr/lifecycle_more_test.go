package taskmgr_test

import (
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

func TestManager_Cancel_GraceTimeoutAborts(t *testing.T) {
	runner := &hangUntilCancelRunner{started: make(chan struct{})}
	mgr := taskmgr.New(runner)
	mgr.SetCancelGrace(1)

	job, err := mgr.Enqueue(t.Context(), taskmgr.RunRequest{
		Agent: "explore", Prompt: "long", Background: true,
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	select {
	case <-runner.started:
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not start")
	}
	if err := mgr.Cancel(t.Context(), job.ID, "enough"); err != nil {
		t.Fatalf("Cancel: %v", err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, ok := mgr.Get(job.ID)
		if ok && got.Status == taskmgr.StatusCancelled && strings.Contains(got.Error, "grace timeout") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	got, _ := mgr.Get(job.ID)
	t.Fatalf("job = %+v, want cancelled (grace timeout)", got)
}

func TestManager_TokenBudgetAndMaxThreads(t *testing.T) {
	t.Parallel()
	mgr := taskmgr.New(&stubRunner{result: "ok"})
	mgr.SetTokenBudget(100)
	if mgr.TokenBudget() != 100 {
		t.Fatalf("TokenBudget = %d, want 100", mgr.TokenBudget())
	}
	mgr.SetTokenBudget(-3)
	if mgr.TokenBudget() != 0 {
		t.Fatalf("negative budget should clamp to 0, got %d", mgr.TokenBudget())
	}
	mgr.SetMaxThreads(2)
	if mgr.MaxThreads() != 2 {
		t.Fatalf("MaxThreads = %d, want 2", mgr.MaxThreads())
	}
	mgr.SetMaxThreads(-1)
	if mgr.MaxThreads() != 0 {
		t.Fatalf("negative threads should clamp to 0, got %d", mgr.MaxThreads())
	}
}

func TestTrySteer_Table(t *testing.T) {
	t.Parallel()
	if _, ok := taskmgr.TrySteer(t.Context()); ok {
		t.Fatal("no channel: want no message")
	}
	ch := make(chan string, 1)
	ctx := taskmgr.WithSteerChannel(t.Context(), ch)
	if _, ok := taskmgr.TrySteer(ctx); ok {
		t.Fatal("empty channel: want no message")
	}
	ch <- "follow-up"
	msg, ok := taskmgr.TrySteer(ctx)
	if !ok || msg != "follow-up" {
		t.Fatalf("got %q ok=%v, want follow-up", msg, ok)
	}
}
