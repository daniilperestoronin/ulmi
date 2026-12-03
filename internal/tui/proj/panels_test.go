package proj

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/sess"
)

func TestDetailsPanel_CopiesStats(t *testing.T) {
	t.Parallel()
	st := sess.Stats{InputTokens: 3, OutputTokens: 4}
	got := DetailsPanel("m", "a", 9, 1.5, st)
	if got.Model != "m" || got.Agent != "a" || got.Tokens != 9 || got.InputTokens != 3 || got.OutputTokens != 4 {
		t.Fatalf("got %+v", got)
	}
	if got.Note == "" {
		t.Fatal("details note must be set")
	}
}

func TestStatusPanel_CopiesStats(t *testing.T) {
	t.Parallel()
	got := StatusPanel(StatusPanelInput{
		Dir: "/tmp", Model: "m", Agent: "a", Mode: "build",
		SessionTokens: 9, Cost: 1.5,
		Stats:        sess.Stats{InputTokens: 3, OutputTokens: 4},
		TasksRunning: 1, MCPConnected: 2, MCPTotal: 3,
	})
	if got.Dir != "/tmp" || got.InputTokens != 3 || got.TasksRunning != 1 || got.MCPTotal != 3 {
		t.Fatalf("got %+v", got)
	}
}
