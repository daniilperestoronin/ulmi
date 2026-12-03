package proj

import (
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

func TestShortID(t *testing.T) {
	t.Parallel()
	if ShortID("abcdefghij") != "abcdefgh" {
		t.Fatal(ShortID("abcdefghij"))
	}
	if ShortID("abc") != "abc" {
		t.Fatal(ShortID("abc"))
	}
}

func TestMergeGlobalJobs_LiveWins(t *testing.T) {
	t.Parallel()
	old := time.Now().Add(-time.Hour)
	newer := time.Now()
	got := MergeGlobalJobs(
		[]taskmgr.Job{{ID: "a", Status: taskmgr.StatusPending, StartedAt: old}},
		[]taskmgr.Job{{ID: "a", Status: taskmgr.StatusRunning, StartedAt: newer}},
	)
	if len(got) != 1 || got[0].Status != taskmgr.StatusRunning {
		t.Fatalf("%+v", got)
	}
}

func TestNextGroupModels_Wraps(t *testing.T) {
	t.Parallel()
	got := NextGroupModels([]string{"a", "b", "c"}, "b")
	if len(got) != 2 || got[0] != "c" || got[1] != "a" {
		t.Fatalf("%v", got)
	}
}

func TestLiveJobs_Nil(t *testing.T) {
	t.Parallel()
	if LiveJobs(nil) != nil {
		t.Fatal("nil manager must return nil")
	}
}

func TestLookupAgent_Builtins(t *testing.T) {
	t.Parallel()
	if _, ok := LookupAgent(nil, "build"); !ok {
		t.Fatal("builtin build must resolve")
	}
}
