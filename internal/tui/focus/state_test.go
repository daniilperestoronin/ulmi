package focus_test

import (
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/focus"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

func TestState_EnterReset(t *testing.T) {
	t.Parallel()

	f := focus.New()
	if f.Active() {
		t.Fatal("new focus must be inactive")
	}
	f.Enter(ops.TaskItem{ID: "job-1"}, "/tmp", true)
	if !f.Active() || f.JobID != "job-1" {
		t.Fatalf("enter: active=%v id=%q", f.Active(), f.JobID)
	}
	f.OpenInterruptMenu()
	if f.Interrupt != focus.InterruptMenu {
		t.Fatal("OpenInterruptMenu must set interrupt menu")
	}
	f.Reset()
	if f.Active() || f.Interrupt != focus.InterruptNone {
		t.Fatal("Reset must clear job and interrupt")
	}
}

func TestFormatBar(t *testing.T) {
	t.Parallel()
	jobs := []ops.TaskItem{
		{ID: "root", Agent: "explore"},
		{ID: "child", Agent: "verifier", ParentJobID: "root", Status: ops.TaskRunning,
			StartedAt: time.Now().Add(-12 * time.Second), ProgressPhase: "read"},
	}
	got := focus.FormatBar(jobs, jobs[1])
	if !strings.Contains(got, "main › explore › verifier") {
		t.Fatalf("breadcrumb missing: %q", got)
	}
	if !strings.Contains(got, "running") || !strings.Contains(got, "read") {
		t.Fatalf("status/step missing: %q", got)
	}
}

func TestInterruptView_Menu(t *testing.T) {
	t.Parallel()
	got := focus.InterruptView(theme.CatppuccinMocha, 80, focus.InterruptMenu, "")
	if !strings.Contains(got, "Steer") {
		t.Fatalf("menu missing Steer: %q", got)
	}
}

func TestClosedOutcome(t *testing.T) {
	t.Parallel()
	out := focus.Closed()
	if !out.ClearBreadcrumb || !out.Relayout || !out.RestoreComposer {
		t.Fatalf("Closed = %+v", out)
	}
}
