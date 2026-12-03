package status_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

func TestPinnedStrip_QueueAndTasksShareChrome(t *testing.T) {
	queue := status.NewQueuePanelModel()
	queue.SetSize(80)
	queue.SetItems([]status.QueueItem{{Text: "follow-up prompt"}})

	tasks := status.NewTaskPanelModel()
	tasks.SetSize(80)
	tasks.SetJobs([]status.PanelJob{{
		Agent:       "implementer",
		Status:      "running",
		Description: "do work",
	}})

	qView := queue.View(theme.CatppuccinMocha)
	tView := tasks.View(theme.CatppuccinMocha)

	for _, view := range []string{qView, tView} {
		if !strings.Contains(view, "─") {
			t.Fatalf("expected top border in pinned strip:\n%s", view)
		}
	}
	if !strings.Contains(qView, "Message queue") {
		t.Fatalf("queue title missing:\n%s", qView)
	}
	if !strings.Contains(tView, "Running tasks") {
		t.Fatalf("tasks title missing:\n%s", tView)
	}
	if !strings.Contains(tView, "/tasks") {
		t.Fatalf("tasks hint should mention /tasks:\n%s", tView)
	}
	if !strings.Contains(qView, "tab focus") {
		t.Fatalf("queue hint missing:\n%s", qView)
	}
	if !strings.Contains(tView, "tab focus") {
		t.Fatalf("tasks hint missing:\n%s", tView)
	}
}

func TestTaskPanelModel_Height_EmptyReportsZero(t *testing.T) {
	m := status.NewTaskPanelModel()
	if m.Height() != 0 {
		t.Fatalf("empty tasks height = %d, want 0", m.Height())
	}
	m.SetJobs([]status.PanelJob{
		{Agent: "a", Status: "running"},
		{Agent: "b", Status: "pending"},
		{Agent: "c", Status: "running"},
		{Agent: "d", Status: "pending"},
	})
	if m.Height() != 5 {
		t.Fatalf("populated height = %d, want 5 (title+3+hint)", m.Height())
	}
}
