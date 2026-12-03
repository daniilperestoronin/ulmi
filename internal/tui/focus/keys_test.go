package focus_test

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/tui/focus"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

func TestState_HandleKey_EscOpensMenuWhenRunning(t *testing.T) {
	t.Parallel()
	f := focus.New()
	f.Enter(ops.TaskItem{ID: "job-1"}, "", false)
	res := f.HandleKey(tea.KeyPressMsg{Code: tea.KeyEscape, Text: "esc"}, true, true)
	if res.Close {
		t.Fatal("esc on running job must open interrupt menu, not close")
	}
	if f.Interrupt != focus.InterruptMenu {
		t.Fatalf("interrupt = %v, want menu", f.Interrupt)
	}
}

func TestState_Send_SteersRunning(t *testing.T) {
	t.Parallel()
	f := focus.New()
	f.Enter(ops.TaskItem{ID: "job-1"}, "", false)
	cmd, notice := f.Send("keep going", true, false)
	if notice != "" || cmd == nil {
		t.Fatalf("notice=%q cmd=%v", notice, cmd)
	}
	msg := cmd()
	steer, ok := msg.(ops.TaskSteerMsg)
	if !ok || steer.Text != "keep going" || steer.ID != "job-1" {
		t.Fatalf("steer = %#v", msg)
	}
}
