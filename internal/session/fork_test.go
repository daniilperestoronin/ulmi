package session_test

import (
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

func TestFork_NewIDAndTitle(t *testing.T) {
	src := &session.Session{
		ID:           "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
		Title:        "Auth refactor",
		CreatedAt:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		UpdatedAt:    time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		Model:        "ollama/qwen3",
		Agent:        "build",
		Messages:     []llm.Message{{Role: llm.RoleUser, Content: "hello"}},
		InputTokens:  10,
		OutputTokens: 20,
		ToolCalls:    3,
		Cost:         0.012,
	}

	forked := session.Fork(src, "")
	if forked.ID == "" || forked.ID == src.ID {
		t.Fatalf("fork ID = %q; want a new non-empty ID", forked.ID)
	}
	if forked.Title != "Fork of Auth refactor" {
		t.Errorf("title = %q; want %q", forked.Title, "Fork of Auth refactor")
	}
	if forked.Model != src.Model || forked.Agent != src.Agent {
		t.Errorf("model/agent not copied: %s/%s", forked.Model, forked.Agent)
	}
	if forked.InputTokens != 10 || forked.OutputTokens != 20 || forked.ToolCalls != 3 {
		t.Errorf("token stats not copied: in=%d out=%d tools=%d",
			forked.InputTokens, forked.OutputTokens, forked.ToolCalls)
	}
	if forked.Cost != 0.012 {
		t.Errorf("cost = %v; want 0.012", forked.Cost)
	}
	if len(forked.Messages) != 1 || forked.Messages[0].Content != "hello" {
		t.Errorf("messages not copied: %+v", forked.Messages)
	}

	// Mutating the fork must not affect the source.
	forked.Messages[0].Content = "changed"
	if src.Messages[0].Content != "hello" {
		t.Error("fork messages share backing array with source")
	}
}

func TestFork_CustomTitle(t *testing.T) {
	src := &session.Session{Title: "Original"}
	forked := session.Fork(src, "Experiment A")
	if forked.Title != "Experiment A" {
		t.Errorf("title = %q; want Experiment A", forked.Title)
	}
}

func TestFork_EmptySourceTitle(t *testing.T) {
	forked := session.Fork(&session.Session{}, "")
	if forked.Title != "Fork of session" {
		t.Errorf("title = %q; want %q", forked.Title, "Fork of session")
	}
}

func TestFork_NilSource(t *testing.T) {
	forked := session.Fork(nil, "")
	if forked == nil || forked.ID == "" {
		t.Fatal("expected non-nil fork with ID")
	}
	if forked.Title != "Fork of session" {
		t.Errorf("title = %q; want %q", forked.Title, "Fork of session")
	}
	if forked.Messages == nil {
		t.Error("nil Messages; want empty slice")
	}
	if forked.Turns == nil {
		t.Error("nil Turns; want empty slice")
	}
}
