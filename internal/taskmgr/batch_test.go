package taskmgr_test

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

type slowRunner struct {
	running atomic.Int32
	peak    atomic.Int32
}

func (r *slowRunner) Run(ctx context.Context, _ taskmgr.RunRequest) (string, error) {
	cur := r.running.Add(1)
	for {
		peak := r.peak.Load()
		if cur <= peak || r.peak.CompareAndSwap(peak, cur) {
			break
		}
	}
	select {
	case <-ctx.Done():
		r.running.Add(-1)
		return "", ctx.Err()
	case <-time.After(80 * time.Millisecond):
		r.running.Add(-1)
		return "ok", nil
	}
}

func TestManager_MaxThreads_LimitsConcurrency(t *testing.T) {
	runner := &slowRunner{}
	mgr := taskmgr.New(runner)
	mgr.SetMaxThreads(2)

	var ids []string
	for i := 0; i < 4; i++ {
		job, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
			Agent:      "explore",
			Prompt:     "work",
			Background: true,
		})
		if err != nil {
			t.Fatalf("enqueue: %v", err)
		}
		ids = append(ids, job.ID)
	}
	if err := mgr.WaitAll(context.Background(), ids); err != nil {
		t.Fatalf("wait: %v", err)
	}
	if peak := runner.peak.Load(); peak > 2 {
		t.Fatalf("peak concurrency = %d, want <= 2", peak)
	}
}

func TestManager_CreateShellParent_AndChildrenSummary(t *testing.T) {
	mgr := taskmgr.New(instantRunner{})
	parent, err := mgr.CreateShellParent(context.Background(), taskmgr.RunRequest{
		Description: "batch/explore",
		Agent:       "explore",
		Prompt:      "fan-out",
	})
	if err != nil {
		t.Fatal(err)
	}
	child, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		Description: "row-1",
		Agent:       "explore",
		Prompt:      "do row",
		Background:  false,
		ParentJobID: parent.ID,
		Depth:       1,
	})
	if err != nil {
		t.Fatal(err)
	}
	summary := taskmgr.FormatChildrenSummary(mgr.List(), parent.ID)
	if !strings.Contains(summary, "Batch results") || !strings.Contains(summary, child.ID[:8]) {
		t.Fatalf("summary = %q", summary)
	}
	tree := taskmgr.BuildTree(mgr.List())
	if len(tree) < 2 || tree[0].Job.ID != parent.ID || tree[1].Level != 1 {
		t.Fatalf("tree = %+v", tree)
	}
}
