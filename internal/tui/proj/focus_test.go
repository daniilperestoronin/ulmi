package proj

import "testing"

func TestLookupFocusJob_Empty(t *testing.T) {
	t.Parallel()
	if _, ok := LookupFocusJob(t.Context(), "", nil, nil, nil); ok {
		t.Fatal("empty id must miss")
	}
}

func TestFocusJobList_NilMgr(t *testing.T) {
	t.Parallel()
	panel := TaskItemsFromJobs(nil)
	if got := FocusJobList(nil, panel); len(got) != len(panel) {
		t.Fatalf("got %d", len(got))
	}
}

func TestTaskPanelJobs_Nil(t *testing.T) {
	t.Parallel()
	if TaskPanelJobs(nil) != nil {
		t.Fatal("nil manager")
	}
}

func TestToolProgress_Detail(t *testing.T) {
	t.Parallel()
	if ToolProgress("run", "") != "run" {
		t.Fatal("empty detail")
	}
	if ToolProgress("run", "file") != "run · file" {
		t.Fatal("joined")
	}
}

func TestActiveCounts_Nil(t *testing.T) {
	t.Parallel()
	r, p := ActiveCounts(nil)
	if r != 0 || p != 0 {
		t.Fatalf("got %d %d", r, p)
	}
}

func TestTokenBudget_Nil(t *testing.T) {
	t.Parallel()
	if TokenBudget(nil) != 0 {
		t.Fatal("nil budget")
	}
}
