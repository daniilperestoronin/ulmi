package chrome

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
)

func TestLeftClick_IgnoresRight(t *testing.T) {
	t.Parallel()
	_, _, ok := LeftClick(tea.MouseClickMsg{Button: tea.MouseRight}, true)
	if ok {
		t.Fatal("right click must be ignored")
	}
}

func TestLeftClick_Disabled(t *testing.T) {
	t.Parallel()
	_, _, ok := LeftClick(tea.MouseClickMsg{Button: tea.MouseLeft}, false)
	if ok {
		t.Fatal("disabled mouse must not click")
	}
}

func TestNewSession_ClearsChat(t *testing.T) {
	t.Parallel()
	out := NewSession()
	if !out.ClearChat || !out.ZeroUsage || !out.ClosePs || out.ChatNotice == "" {
		t.Fatalf("out=%+v", out)
	}
	reset := ResetSession()
	if reset.ChatNotice != "" {
		t.Fatal("ResetSession must not add a notice before the system prompt rebuild")
	}
}

func TestQueueFull_Toasts(t *testing.T) {
	t.Parallel()
	out := QueueFull()
	if out.ToastText == "" || !out.Relayout {
		t.Fatalf("out=%+v", out)
	}
}

func TestPinnedFrom_Nil(t *testing.T) {
	t.Parallel()
	if PinnedFrom(nil, nil, 0, theme.Theme{}) != nil {
		t.Fatal("nil overlay/chrome must paint nothing")
	}
}

func TestSnapshotSID(t *testing.T) {
	t.Parallel()
	if SnapshotSID("") != "ephemeral" {
		t.Fatal("empty session uses ephemeral")
	}
	if SnapshotSID("abc") != "abc" {
		t.Fatal("live session id is kept")
	}
}

func TestRebindSnapshot_NilOpen(t *testing.T) {
	t.Parallel()
	b := RebindSnapshot(nil, "sid", "sess", ".", nil)
	if !b.Skip || b.SID != "sid" {
		t.Fatalf("b=%+v", b)
	}
}

func TestBlocksOpenAndScroll(t *testing.T) {
	t.Parallel()
	if !BlocksOpen(true, false) || !BlocksOpen(false, true) || BlocksOpen(false, false) {
		t.Fatal("BlocksOpen")
	}
	if BlocksScroll(true, true) || !BlocksScroll(false, true) || BlocksScroll(false, false) {
		t.Fatal("BlocksScroll")
	}
}

func TestRestartAssistant_Nil(t *testing.T) {
	t.Parallel()
	RestartAssistant(nil)
	FlushChat(nil, "t", "x")
	AddToolNotices(nil, []string{"n"})
}

func TestSoftTimeoutNotice_Bash(t *testing.T) {
	t.Parallel()
	if SoftTimeoutNotice(true) == SoftTimeoutNotice(false) {
		t.Fatal("bash vs tool notices must differ")
	}
}

func TestCustomCommandNotices(t *testing.T) {
	t.Parallel()
	got := CustomCommandNotices([]string{"warn"}, []string{"dup"})
	if len(got) != 2 || !strings.Contains(got[0], "warn") || !strings.Contains(got[1], "/dup") {
		t.Fatalf("got %v", got)
	}
}

func TestUndoUnavailable(t *testing.T) {
	t.Parallel()
	if UndoUnavailable == "" {
		t.Fatal("undo unavailable notice")
	}
}
