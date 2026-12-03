package chrome

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

func TestSanitizeOSC_StripsControl(t *testing.T) {
	t.Parallel()
	got := SanitizeOSC("hi\a\033there\nworld")
	if strings.ContainsAny(got, "\a\033\n") {
		t.Fatalf("control chars remain: %q", got)
	}
}

func TestPlanTaskEvent_OpensPanelOnStarted(t *testing.T) {
	t.Parallel()
	ev := ops.TaskEvent{
		Kind: "started",
		Job:  ops.TaskItem{ID: "abcdefghij", Agent: "explore", Background: true},
	}
	plan := PlanTaskEvent(ev, "abcdefgh", false)
	if !plan.TrackLive || !plan.OpenPanel || !plan.Relayout {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestApplyTaskEvent_OpensPanel(t *testing.T) {
	t.Parallel()
	st := New()
	m := chat.NewChatModel()
	ev := ops.TaskEvent{
		Kind: "started",
		Job:  ops.TaskItem{ID: "abcdefghij", Agent: "explore", Background: true},
	}
	jobs := []ops.TaskItem{{ID: "abcdefghij", Agent: "explore", Status: ops.TaskRunning, Background: true}}
	out := st.ApplyTaskEvent(&m, ev, TaskEventApply{
		ShortID: "abcdefgh",
		Width:   80,
		Jobs:    jobs,
	})
	if !out.Relayout || !st.ShowTaskPanel {
		t.Fatalf("out=%+v show=%v", out, st.ShowTaskPanel)
	}
}

func TestTaskEventToast_Completed(t *testing.T) {
	t.Parallel()
	text, kind := TaskEventToast("explore", "abcdef12", "completed", "")
	if kind != status.ToastSuccess {
		t.Fatalf("kind = %v", kind)
	}
	if !strings.Contains(text, "explore") {
		t.Fatalf("text = %q", text)
	}
}
