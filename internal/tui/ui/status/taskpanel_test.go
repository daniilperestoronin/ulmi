package status_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

func TestTaskPanelModel_View_ShowsLeaderHint(t *testing.T) {
	m := status.NewTaskPanelModel()
	m.SetSize(80)
	got := m.View(theme.CatppuccinMocha)
	if !strings.Contains(got, "Running tasks") {
		t.Fatalf("view missing Running tasks title:\n%s", got)
	}
	if !strings.Contains(got, "ctrl+x b toggle") {
		t.Fatalf("view missing leader toggle hint:\n%s", got)
	}
	if !strings.Contains(got, "tab focus") {
		t.Fatalf("view missing tab focus hint:\n%s", got)
	}
	if !strings.Contains(got, "/tasks") {
		t.Fatalf("view missing /tasks hint:\n%s", got)
	}
	m.SetFocus(true)
	got = m.View(theme.CatppuccinMocha)
	if !strings.Contains(got, "enter session") {
		t.Fatalf("focused view missing enter session hint:\n%s", got)
	}
	if !strings.Contains(got, "/tasks all") {
		t.Fatalf("focused view missing /tasks all hint:\n%s", got)
	}
}
