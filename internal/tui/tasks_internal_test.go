package tui

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
)

func TestParseBatchArgs_Basic(t *testing.T) {
	got := proj.ParseBatchArgs("/batch explore audit all handlers")
	if got.Agent != "explore" {
		t.Errorf("agent = %q", got.Agent)
	}
	if got.Prompt != "audit all handlers" {
		t.Errorf("prompt = %q", got.Prompt)
	}
}

func TestParseBatchArgs_WithFlags(t *testing.T) {
	got := proj.ParseBatchArgs(`/batch implementer --glob "**/*.go" --parallel 6 --background --worktree --grade fix {{file}}`)
	if got.Agent != "implementer" {
		t.Errorf("agent = %q", got.Agent)
	}
	if got.Glob != "**/*.go" {
		t.Errorf("glob = %q", got.Glob)
	}
	if got.Parallel != 6 {
		t.Errorf("parallel = %d", got.Parallel)
	}
	if !got.Background || !got.Worktree || !got.Grade {
		t.Errorf("flags background=%v worktree=%v grade=%v", got.Background, got.Worktree, got.Grade)
	}
	if got.Prompt != "fix {{file}}" {
		t.Errorf("prompt = %q", got.Prompt)
	}
}

func TestParseBatchArgs_QuotedGlob(t *testing.T) {
	got := proj.ParseBatchArgs(`/batch explore --glob "internal/**/*.go" summarize`)
	if got.Glob != "internal/**/*.go" {
		t.Errorf("glob = %q", got.Glob)
	}
	if got.Prompt != "summarize" {
		t.Errorf("prompt = %q", got.Prompt)
	}
}

func TestParseBatchArgs_Empty(t *testing.T) {
	got := proj.ParseBatchArgs("/batch")
	if got.Agent != "" || got.Prompt != "" {
		t.Errorf("expected empty args, got %+v", got)
	}
}

func TestSplitBatchTokens(t *testing.T) {
	tokens := proj.SplitBatchTokens(`explore --glob "a b.go" audit files`)
	if len(tokens) != 5 {
		t.Fatalf("tokens = %v", tokens)
	}
	if tokens[2] != "a b.go" {
		t.Errorf("quoted token = %q", tokens[2])
	}
}

func TestTruncateBatch(t *testing.T) {
	if proj.TruncateBatch("short", 10) != "short" {
		t.Fatal("short string changed")
	}
	got := proj.TruncateBatch("0123456789abcdef", 10)
	if !strings.HasSuffix(got, "…") || len([]rune(got)) != 11 {
		t.Errorf("truncate = %q", got)
	}
}
