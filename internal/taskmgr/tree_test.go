package taskmgr_test

import (
	"context"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

func TestBuildTree_NestedOrderAndDescendants(t *testing.T) {
	jobs := []taskmgr.Job{
		{ID: "root", Agent: "explore", Depth: 0},
		{ID: "child", Agent: "implementer", ParentJobID: "root", Depth: 1},
		{ID: "grand", Agent: "verifier", ParentJobID: "child", Depth: 2},
		{ID: "sibling", Agent: "bash-runner", Depth: 0},
	}
	tree := taskmgr.BuildTree(jobs)
	if len(tree) != 4 {
		t.Fatalf("len = %d, want 4", len(tree))
	}
	want := []struct {
		id    string
		level int
		desc  int
	}{
		{"root", 0, 2},
		{"child", 1, 1},
		{"grand", 2, 0},
		{"sibling", 0, 0},
	}
	for i, w := range want {
		if tree[i].Job.ID != w.id || tree[i].Level != w.level || tree[i].Descendants != w.desc {
			t.Errorf("[%d] id=%s level=%d desc=%d, want %+v",
				i, tree[i].Job.ID, tree[i].Level, tree[i].Descendants, w)
		}
	}
}

func TestBuildTree_OrphanBecomesRoot(t *testing.T) {
	jobs := []taskmgr.Job{
		{ID: "orphan", Agent: "explore", ParentJobID: "missing", Depth: 1},
	}
	tree := taskmgr.BuildTree(jobs)
	if len(tree) != 1 || tree[0].Level != 0 {
		t.Fatalf("orphan should be root: %+v", tree)
	}
}

func TestBreadcrumb_Chain(t *testing.T) {
	jobs := []taskmgr.Job{
		{ID: "a", Agent: "explore"},
		{ID: "b", Agent: "implementer", ParentJobID: "a"},
		{ID: "c", Agent: "verifier", ParentJobID: "b"},
	}
	got := taskmgr.Breadcrumb(jobs, "c")
	want := "main › explore › implementer › verifier"
	if got != want {
		t.Errorf("Breadcrumb = %q, want %q", got, want)
	}
}

func TestBreadcrumb_TopLevel(t *testing.T) {
	jobs := []taskmgr.Job{{ID: "a", Agent: "explore"}}
	got := taskmgr.Breadcrumb(jobs, "a")
	if got != "main › explore" {
		t.Errorf("got %q", got)
	}
}

func TestFormatProgressLine(t *testing.T) {
	cases := []struct {
		name string
		job  taskmgr.Job
		want string
	}{
		{
			name: "depth only",
			job:  taskmgr.Job{Depth: 2},
			want: "depth-2",
		},
		{
			name: "with phase",
			job:  taskmgr.Job{Depth: 1, ProgressPhase: "implementing"},
			want: "depth-1 · implementing",
		},
		{
			name: "with detail",
			job: taskmgr.Job{
				Depth: 2, ProgressPhase: "verifying", ProgressDetail: "round 1/2",
			},
			want: "depth-2 · verifying · round 1/2",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := taskmgr.FormatProgressLine(tc.job)
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTreePrefix(t *testing.T) {
	if got := taskmgr.TreePrefix(0, true); got != "" {
		t.Errorf("level 0 = %q", got)
	}
	if got := taskmgr.TreePrefix(1, true); got != "└─ " {
		t.Errorf("level 1 last = %q", got)
	}
	if got := taskmgr.TreePrefix(1, false); got != "├─ " {
		t.Errorf("level 1 mid = %q", got)
	}
	if got := taskmgr.TreePrefix(2, true); got != "│ └─ " {
		t.Errorf("level 2 last = %q", got)
	}
}

func TestManager_Enqueue_SetsParentJobIDAndDepth(t *testing.T) {
	runner := &nestedAwareRunner{}
	mgr := taskmgr.New(runner)

	parent, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		ID: "parent-job", Agent: "explore", Prompt: "p", Depth: 0,
	})
	if err != nil {
		t.Fatalf("parent: %v", err)
	}
	if parent.Depth != 0 || parent.ParentJobID != "" {
		t.Errorf("parent Depth=%d ParentJobID=%q", parent.Depth, parent.ParentJobID)
	}

	childCtx := taskmgr.WithJobID(context.Background(), parent.ID)
	child, err := mgr.Enqueue(childCtx, taskmgr.RunRequest{
		ID: "child-job", Agent: "implementer", Prompt: "c", Depth: 1,
	})
	if err != nil {
		t.Fatalf("child: %v", err)
	}
	if child.ParentJobID != parent.ID {
		t.Errorf("ParentJobID = %q, want %q", child.ParentJobID, parent.ID)
	}
	if child.Depth != 1 {
		t.Errorf("Depth = %d, want 1", child.Depth)
	}
}

type nestedAwareRunner struct{}

func (n *nestedAwareRunner) Run(_ context.Context, _ taskmgr.RunRequest) (string, error) {
	return "ok", nil
}

func TestJobIDFromContext(t *testing.T) {
	if got := taskmgr.JobIDFromContext(context.Background()); got != "" {
		t.Errorf("empty ctx = %q", got)
	}
	ctx := taskmgr.WithJobID(context.Background(), "job-1")
	if got := taskmgr.JobIDFromContext(ctx); got != "job-1" {
		t.Errorf("got %q", got)
	}
}

func TestManager_Execute_InjectsJobIDIntoRunnerContext(t *testing.T) {
	var sawID string
	var sawLogJob string
	runner := &ctxCaptureRunner{onRun: func(ctx context.Context, _ taskmgr.RunRequest) {
		sawID = taskmgr.JobIDFromContext(ctx)
		for _, a := range logger.Attrs(ctx) {
			if a.Key == logger.AttrJobID {
				sawLogJob = a.Value.String()
			}
		}
	}}
	mgr := taskmgr.New(runner)
	job, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		ID: "exec-job", Agent: "explore", Prompt: "p",
	})
	if err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if sawID != job.ID {
		t.Errorf("runner saw JobID %q, want %q", sawID, job.ID)
	}
	if sawLogJob != job.ID {
		t.Errorf("logger job_id = %q, want %q", sawLogJob, job.ID)
	}
}

func TestManager_NestedBackground_SetsParentJobID(t *testing.T) {
	var mgr *taskmgr.Manager
	runner := &nestedSpawnRunner{}
	mgr = taskmgr.New(runner)
	runner.mgr = mgr

	parent, err := mgr.Enqueue(context.Background(), taskmgr.RunRequest{
		ID: "parent", Agent: "explore", Prompt: "spawn child", Background: true, Depth: 0,
	})
	if err != nil {
		t.Fatalf("parent: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	var child taskmgr.Job
	found := false
	for time.Now().Before(deadline) {
		for _, j := range mgr.List() {
			if j.ID == "child" {
				child, found = j, true
				break
			}
		}
		if found {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !found {
		t.Fatal("nested child job not created")
	}
	if child.ParentJobID != parent.ID {
		t.Errorf("ParentJobID = %q, want %q", child.ParentJobID, parent.ID)
	}
	if child.Depth != 1 {
		t.Errorf("Depth = %d, want 1", child.Depth)
	}
	// Wait until parent finishes so List is stable.
	for time.Now().Before(deadline) {
		if p, ok := mgr.Get(parent.ID); ok && p.Status == taskmgr.StatusDone {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tree := taskmgr.BuildTree(mgr.List())
	if len(tree) < 2 || tree[0].Job.ID != "parent" || tree[0].Descendants < 1 || tree[1].Level != 1 {
		t.Fatalf("tree = %+v", tree)
	}
}

type nestedSpawnRunner struct {
	mgr *taskmgr.Manager
}

func (n *nestedSpawnRunner) Run(ctx context.Context, req taskmgr.RunRequest) (string, error) {
	// Only the parent job spawns; the child is a leaf.
	if req.ID != "parent" {
		return "child-done", nil
	}
	_, err := n.mgr.Enqueue(ctx, taskmgr.RunRequest{
		ID: "child", Agent: "implementer", Prompt: "nested", Background: true, Depth: 1,
	})
	return "parent-done", err
}

type ctxCaptureRunner struct {
	onRun func(context.Context, taskmgr.RunRequest)
}

func (c *ctxCaptureRunner) Run(ctx context.Context, req taskmgr.RunRequest) (string, error) {
	if c.onRun != nil {
		c.onRun(ctx, req)
	}
	return "ok", nil
}
