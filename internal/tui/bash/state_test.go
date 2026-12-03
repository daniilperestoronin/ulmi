package bash_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/bash"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

func TestState_ResetAfterDone(t *testing.T) {
	t.Parallel()

	tm := strip.NewTerminalModel("zsh", "echo", "cid", 80)
	b := bash.State{
		Terminal:  &tm,
		PID:       42,
		OrigCalls: []llm.ToolCall{{ID: "c1", Name: "bash"}},
	}
	b.ResetAfterDone()
	if b.Terminal != nil || b.PID != 0 || b.OrigCalls != nil {
		t.Fatalf("ResetAfterDone left state: terminal=%v pid=%d calls=%v", b.Terminal, b.PID, b.OrigCalls)
	}
}

func TestState_Running(t *testing.T) {
	t.Parallel()

	var b bash.State
	if b.Running() {
		t.Fatal("empty state must not be running")
	}
}

func TestState_Paint_Empty(t *testing.T) {
	t.Parallel()

	var b *bash.State
	if b.Paint(theme.CatppuccinMocha) != "" {
		t.Fatal("nil state paints empty")
	}
	s := bash.New()
	if s.Paint(theme.CatppuccinMocha) != "" {
		t.Fatal("new state paints empty")
	}
}

func TestState_InlinePaint_UsesTerminalView(t *testing.T) {
	t.Parallel()

	tm := strip.NewTerminalModel("zsh", "echo hi", "cid", 80)
	b := bash.State{Terminal: &tm}
	out := b.InlinePaint(theme.CatppuccinMocha)
	if out.InlineConfirm == "" {
		t.Fatal("InlinePaint must return a confirm string")
	}
	if out.ClearInline {
		t.Fatal("InlinePaint must not clear")
	}
}

func TestClearInlineConfirm(t *testing.T) {
	t.Parallel()
	out := bash.ClearInlineConfirm()
	if !out.ClearInline || out.InlineConfirm != "" {
		t.Fatalf("ClearInlineConfirm = %+v", out)
	}
}

func TestNew_SeedsShellMgr(t *testing.T) {
	t.Parallel()
	b := bash.New()
	if b == nil || b.ShellMgr == nil {
		t.Fatal("New must allocate State and ShellMgr")
	}
}

func TestState_BeginAgent(t *testing.T) {
	t.Parallel()
	tm := strip.NewTerminalModel("zsh", "ls", "cid", 80)
	b := bash.New()
	b.BeginAgent(&tm, []llm.ToolCall{{ID: "c1"}}, nil, nil)
	if b.Mode != bash.ModeAgent || b.Terminal == nil || len(b.OrigCalls) != 1 {
		t.Fatalf("BeginAgent = %+v", b)
	}
}
