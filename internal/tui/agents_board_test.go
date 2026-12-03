package tui

import (
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
)

func TestSortJobsByStartedDesc_OrdersNewestFirst(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	jobs := []taskmgr.Job{
		{ID: "old", StartedAt: t0},
		{ID: "new", StartedAt: t0.Add(time.Hour)},
		{ID: "mid", StartedAt: t0.Add(30 * time.Minute)},
	}
	proj.SortJobsByStartedDesc(jobs)
	if jobs[0].ID != "new" || jobs[1].ID != "mid" || jobs[2].ID != "old" {
		t.Fatalf("order = %s %s %s, want new mid old", jobs[0].ID, jobs[1].ID, jobs[2].ID)
	}
}

func TestOpenAgentsDispatcher_SetsGlobalOverlay(t *testing.T) {
	app := New(subagentAskMockProvider{}, "mock/model", nil)
	app.width, app.height = 80, 24
	got := openAgentsDispatcher(app)
	if !got.overlay.Showing(tuioverlay.Tasks) {
		t.Fatal("openAgentsDispatcher must open the tasks overlay")
	}
	if !got.chrome.TasksGlobal {
		t.Fatal("openAgentsDispatcher must mark the board as cross-session")
	}
}
