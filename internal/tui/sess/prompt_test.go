package sess

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/permission"
)

func TestGoalSlash_SetAndClear(t *testing.T) {
	t.Parallel()
	goal, notice, refresh := GoalSlash("", "ship it")
	if goal != "ship it" || !refresh || !strings.Contains(notice, "ship it") {
		t.Fatalf("set: goal=%q notice=%q refresh=%v", goal, notice, refresh)
	}
	goal, notice, refresh = GoalSlash("ship it", "clear")
	if goal != "" || !refresh || !strings.Contains(notice, "cleared") {
		t.Fatalf("clear: goal=%q notice=%q refresh=%v", goal, notice, refresh)
	}
}

func TestDynamicSystem_IncludesGoal(t *testing.T) {
	t.Parallel()
	got := DynamicSystem(permission.ModePlan, "ship the feature", "")
	if !strings.Contains(got, "ship the feature") {
		t.Fatalf("missing goal:\n%s", got)
	}
}

func TestShouldAutoCompact_Guards(t *testing.T) {
	t.Parallel()
	if ShouldAutoCompact(1000, 10_000, 0, 0, 10, false) {
		t.Fatal("must not compact below threshold")
	}
	if ShouldAutoCompact(1000, 10_000, 10_000, 0, 10, true) {
		t.Fatal("must not compact while in flight")
	}
}
