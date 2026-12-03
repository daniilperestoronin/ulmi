package taskmgr_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

const (
	steerRaceRounds = 50
	steerRaceHammer = 16
)

// hangUntilCancelRunner blocks until the job context is cancelled.
type hangUntilCancelRunner struct {
	started chan struct{}
}

func (r *hangUntilCancelRunner) Run(ctx context.Context, _ taskmgr.RunRequest) (string, error) {
	if r.started != nil {
		close(r.started)
	}
	<-ctx.Done()
	return "", ctx.Err()
}

func TestManager_Steer_ConcurrentWithJobEnd_NoPanic(t *testing.T) {
	t.Parallel()
	for range steerRaceRounds {
		runSteerCancelRace(t)
	}
}

func runSteerCancelRace(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	runner := &hangUntilCancelRunner{started: make(chan struct{})}
	mgr := taskmgr.New(runner)
	mgr.SetCancelGrace(3600) // keep grace timers from firing during the race
	job, err := mgr.Enqueue(ctx, taskmgr.RunRequest{
		Agent:      "explore",
		Prompt:     "race",
		Background: true,
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}

	select {
	case <-runner.started:
	case <-time.After(2 * time.Second):
		t.Fatal("runner did not start")
	}

	var wg sync.WaitGroup
	wg.Add(steerRaceHammer)
	for range steerRaceHammer {
		go func() {
			defer wg.Done()
			defer func() {
				if rec := recover(); rec != nil {
					t.Errorf("panic during Steer/Cancel: %v", rec)
				}
			}()
			_ = mgr.Steer(ctx, job.ID, "follow-up")
			_ = mgr.Cancel(ctx, job.ID, "stop")
		}()
	}

	if !mgr.Abort(ctx, job.ID) {
		t.Fatal("Abort returned false")
	}
	wg.Wait()

	deadline := time.Now().Add(2 * time.Second)
	var got taskmgr.Job
	for time.Now().Before(deadline) {
		j, ok := mgr.Get(job.ID)
		if !ok {
			t.Fatal("job disappeared")
		}
		got = j
		if got.Status != taskmgr.StatusPending && got.Status != taskmgr.StatusRunning {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if got.Status == taskmgr.StatusPending || got.Status == taskmgr.StatusRunning {
		t.Fatalf("job still active: status=%q", got.Status)
	}

	if err := mgr.Steer(ctx, job.ID, "after end"); err == nil {
		t.Fatal("Steer after job end: want error")
	}
	if err := mgr.Cancel(ctx, job.ID, "after end"); err == nil {
		t.Fatal("Cancel after job end: want error")
	}
}

func TestManager_Steer_NotRunning(t *testing.T) {
	t.Parallel()
	mgr := taskmgr.New(&stubRunner{result: "done"})
	job, err := mgr.Enqueue(t.Context(), taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "quick",
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if err := mgr.Steer(t.Context(), job.ID, "too late"); err == nil {
		t.Fatal("Steer on finished job: want error")
	}
	if err := mgr.Steer(t.Context(), "missing", "x"); err == nil {
		t.Fatal("Steer on missing job: want error")
	}
}

func TestManager_Cancel_NotRunning(t *testing.T) {
	t.Parallel()
	mgr := taskmgr.New(&stubRunner{result: "done"})
	job, err := mgr.Enqueue(t.Context(), taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "quick",
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if err := mgr.Cancel(t.Context(), job.ID, "too late"); err == nil {
		t.Fatal("Cancel on finished job: want error")
	}
	if err := mgr.Cancel(t.Context(), "missing", "x"); err == nil {
		t.Fatal("Cancel on missing job: want error")
	}
}

func TestManager_Steer_EmptyMessage(t *testing.T) {
	t.Parallel()
	mgr := taskmgr.New(&stubRunner{result: "done"})
	if err := mgr.Steer(t.Context(), "any", "   "); err == nil {
		t.Fatal("empty Steer: want error")
	}
}

func TestManager_SetParentSession_ConcurrentEnqueue_NoRace(t *testing.T) {
	t.Parallel()
	mgr := taskmgr.New(&stubRunner{result: "ok"})
	ctx := t.Context()
	ids := []string{"sess-a", "sess-b", "sess-c", "sess-d"}
	const n = 32
	var wg sync.WaitGroup
	wg.Add(n * 3)
	for i := range n {
		id := ids[i%len(ids)]
		go func() {
			defer wg.Done()
			mgr.SetParentSession(id)
		}()
		go func() {
			defer wg.Done()
			if _, err := mgr.Enqueue(ctx, taskmgr.RunRequest{Agent: "explore", Prompt: "p"}); err != nil {
				t.Errorf("Enqueue: %v", err)
			}
		}()
		go func() {
			defer wg.Done()
			if _, err := mgr.CreateShellParent(ctx, taskmgr.RunRequest{Description: "batch"}); err != nil {
				t.Errorf("CreateShellParent: %v", err)
			}
		}()
	}
	wg.Wait()
}
