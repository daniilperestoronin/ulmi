package ops_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

func TestBuildTaskTree_ParentChildOrder(t *testing.T) {
	t.Parallel()
	jobs := []ops.TaskItem{
		{ID: "root", Agent: "explore", Status: ops.TaskDone},
		{ID: "child", Agent: "implementer", ParentJobID: "root", Status: ops.TaskRunning},
		{ID: "orphan", Agent: "verifier", ParentJobID: "missing", Status: ops.TaskPending},
	}
	tree := ops.BuildTaskTree(jobs)
	if len(tree) != 3 {
		t.Fatalf("len = %d", len(tree))
	}
	if tree[0].Job.ID != "root" || tree[0].Level != 0 || tree[0].Descendants != 1 {
		t.Fatalf("root = %+v", tree[0])
	}
	if tree[1].Job.ID != "child" || tree[1].Level != 1 || !tree[1].LastSibling {
		t.Fatalf("child = %+v", tree[1])
	}
	if tree[2].Job.ID != "orphan" || tree[2].Level != 0 {
		t.Fatalf("orphan must be a root, got %+v", tree[2])
	}
}

func TestTaskBreadcrumb_Chain(t *testing.T) {
	t.Parallel()
	jobs := []ops.TaskItem{
		{ID: "a", Agent: "explore"},
		{ID: "b", Agent: "implementer", ParentJobID: "a"},
		{ID: "c", Agent: "verifier", ParentJobID: "b"},
	}
	got := ops.TaskBreadcrumb(jobs, "c")
	want := "main › explore › implementer › verifier"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFormatTaskProgressLine_IncludesPhase(t *testing.T) {
	t.Parallel()
	got := ops.FormatTaskProgressLine(ops.TaskItem{
		Depth: 2, ProgressPhase: "verifying", ProgressDetail: "round 1/2",
	})
	want := "depth-2 · verifying · round 1/2"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestTaskTreePrefix(t *testing.T) {
	t.Parallel()
	if got := ops.TaskTreePrefix(0, true); got != "" {
		t.Fatalf("level 0 = %q", got)
	}
	if got := ops.TaskTreePrefix(1, true); got != "└─ " {
		t.Fatalf("last = %q", got)
	}
	if got := ops.TaskTreePrefix(1, false); got != "├─ " {
		t.Fatalf("mid = %q", got)
	}
}
