package list_test

import (
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func TestSessionsModel_View_ShowsTitleAndAgent(t *testing.T) {
	m := list.NewSessionsModel([]list.SessionItem{{
		ID: "s1", Title: "Fix overlay", Model: "mock/model", Agent: "coder",
		UpdatedAt: time.Now(), MessageCount: 4,
	}})
	m.SetSize(80, 24)
	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "Fix overlay") {
		t.Fatalf("missing title: %q", out)
	}
	if !strings.Contains(out, "coder") {
		t.Fatalf("missing agent: %q", out)
	}
	if !strings.Contains(out, "4 msgs") {
		t.Fatalf("missing message count: %q", out)
	}
}

func TestSessionsModel_View_Empty(t *testing.T) {
	m := list.NewSessionsModel(nil)
	m.SetSize(80, 24)
	out := m.View(theme.CatppuccinMocha)
	if !strings.Contains(out, "No sessions") {
		t.Fatalf("got %q", out)
	}
}
