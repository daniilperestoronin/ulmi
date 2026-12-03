package taskmgr_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

func TestReportUsage_InvokesFunc(t *testing.T) {
	var got llm.Usage
	ctx := taskmgr.WithUsage(context.Background(), func(u llm.Usage) {
		got = u
	})
	taskmgr.ReportUsage(ctx, llm.Usage{InputTokens: 11, OutputTokens: 2})
	if got.InputTokens != 11 || got.OutputTokens != 2 {
		t.Errorf("got = %+v", got)
	}
}

func TestReportUsage_NilSafeAndSkipsZero(t *testing.T) {
	called := false
	ctx := taskmgr.WithUsage(context.Background(), func(llm.Usage) { called = true })
	taskmgr.ReportUsage(context.Background(), llm.Usage{InputTokens: 1})
	taskmgr.ReportUsage(ctx, llm.Usage{})
	if called {
		t.Error("zero usage must not invoke reporter")
	}
}

type usageReportingRunner struct{}

func (usageReportingRunner) Run(ctx context.Context, _ taskmgr.RunRequest) (string, error) {
	taskmgr.ReportUsage(ctx, llm.Usage{InputTokens: 40, OutputTokens: 10, CacheReadTokens: 5})
	taskmgr.ReportUsage(ctx, llm.Usage{InputTokens: 10, OutputTokens: 5})
	return "ok", nil
}

func TestManager_Enqueue_AccumulatesReportedUsage(t *testing.T) {
	mgr := taskmgr.New(usageReportingRunner{})
	job, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "count tokens",
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	// Cache reads are folded into Job.InputTokens by the manager.
	if job.InputTokens != 55 || job.OutputTokens != 15 {
		t.Errorf("job tokens in=%d out=%d, want 55/15", job.InputTokens, job.OutputTokens)
	}
	got, ok := mgr.Get(job.ID)
	if !ok {
		t.Fatal("job missing from manager")
	}
	if got.InputTokens != 55 || got.OutputTokens != 15 {
		t.Errorf("stored job tokens in=%d out=%d", got.InputTokens, got.OutputTokens)
	}
}

type budgetRunner struct {
	usages []llm.Usage
}

func (r budgetRunner) Run(ctx context.Context, _ taskmgr.RunRequest) (string, error) {
	for _, u := range r.usages {
		taskmgr.ReportUsage(ctx, u)
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
		}
	}
	return "ok", nil
}

func TestManager_TokenBudget_AutoAborts(t *testing.T) {
	mgr := taskmgr.New(budgetRunner{usages: []llm.Usage{
		{InputTokens: 80, OutputTokens: 10},
		{InputTokens: 50, OutputTokens: 10},
	}})
	mgr.SetTokenBudget(100)
	job, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent:  "explore",
		Prompt: "blow budget",
	})
	if err == nil {
		t.Fatal("expected budget cancel error")
	}
	got, ok := mgr.Get(job.ID)
	if !ok {
		t.Fatal("job missing")
	}
	if got.Status != taskmgr.StatusCancelled {
		t.Fatalf("status = %s, want cancelled", got.Status)
	}
	if !strings.Contains(got.Error, "token budget exceeded") {
		t.Fatalf("error = %q", got.Error)
	}
}

func TestManager_ActiveCounts(t *testing.T) {
	mgr := taskmgr.New(&stubRunner{delay: 5 * time.Second})
	_, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Agent: "a", Prompt: "1", Background: true,
	})
	if err != nil {
		t.Fatalf("enqueue: %v", err)
	}
	// Give the worker a moment to leave pending.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		running, pending := mgr.ActiveCounts()
		if running+pending > 0 {
			if running+pending != 1 {
				t.Fatalf("active = %d+%d", running, pending)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("expected active job")
}
