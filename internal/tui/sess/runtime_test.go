package sess

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

func TestRuntime_ResetKeepingSystem(t *testing.T) {
	t.Parallel()

	s := &Runtime{
		History: []llm.Message{
			{Role: llm.RoleSystem, Content: "sys"},
			{Role: llm.RoleUser, Content: "hi"},
		},
		ID:    "abc",
		Title: "t",
		Goal:  "g",
		Stats: Stats{InputTokens: 9},
	}
	s.ResetKeepingSystem()
	if len(s.History) != 1 || s.History[0].Role != llm.RoleSystem {
		t.Fatalf("history = %#v", s.History)
	}
	if s.ID != "" || s.Title != "" || s.Goal != "" {
		t.Fatal("identity must clear")
	}
	if s.Stats.InputTokens != 0 {
		t.Fatal("stats must reset")
	}

	empty := &Runtime{History: []llm.Message{{Role: llm.RoleUser, Content: "x"}}}
	empty.ResetKeepingSystem()
	if empty.History != nil {
		t.Fatalf("non-system history should clear, got %#v", empty.History)
	}
}

func TestRuntime_LoadFrom(t *testing.T) {
	t.Parallel()

	s := &Runtime{Goal: "keep-me-not"}
	sess := &session.Session{
		ID:          "id-1",
		Title:       "hello",
		Messages:    []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
		InputTokens: 4,
	}
	s.LoadFrom(sess)
	if s.ID != "id-1" || s.Title != "hello" || s.Goal != "" {
		t.Fatalf("id=%q title=%q goal=%q", s.ID, s.Title, s.Goal)
	}
	if len(s.History) != 1 || s.History[0].Content != "hi" {
		t.Fatalf("history = %#v", s.History)
	}
	if s.Stats.InputTokens != 4 {
		t.Fatalf("stats.InputTokens = %d", s.Stats.InputTokens)
	}
}

func TestRuntime_ApplySystem(t *testing.T) {
	t.Parallel()

	s := &Runtime{History: []llm.Message{
		{Role: llm.RoleSystem, Content: "old"},
		{Role: llm.RoleUser, Content: "hi"},
	}}
	s.ApplySystem("base", "dyn")
	if len(s.History) != 3 {
		t.Fatalf("len = %d, want 3", len(s.History))
	}
	if s.History[0].Content != "base" || s.History[1].Content != "dyn" || s.History[2].Content != "hi" {
		t.Fatalf("history = %#v", s.History)
	}
}

func TestRuntime_CanFork(t *testing.T) {
	t.Parallel()

	s := &Runtime{History: []llm.Message{{Role: llm.RoleSystem, Content: "sys"}}}
	if s.CanFork() {
		t.Fatal("system-only history is not forkable")
	}
	s.History = append(s.History, llm.Message{Role: llm.RoleUser, Content: "hi"})
	if !s.CanFork() {
		t.Fatal("user message should be forkable")
	}
}

func TestRuntime_BuildForPersist_AssignsID(t *testing.T) {
	t.Parallel()

	s := &Runtime{History: []llm.Message{{Role: llm.RoleUser, Content: "hello world"}}}
	got := s.BuildForPersist("mock/model", "build", 1.5)
	if got.ID == "" || s.ID == "" {
		t.Fatal("BuildForPersist must assign an id")
	}
	if got.Title == "" || s.Title == "" {
		t.Fatal("BuildForPersist must assign a title")
	}
	if got.Model != "mock/model" || got.Agent != "build" || got.Cost != 1.5 {
		t.Fatalf("snapshot fields: %+v", got)
	}
}

func TestRuntime_SaveCmd_NilWhenNothingToSave(t *testing.T) {
	t.Parallel()

	s := &Runtime{}
	if cmd := s.SaveCmd(t.Context(), "m", "build", 0); cmd != nil {
		t.Fatal("empty runtime must not save")
	}
	s.ID = "x"
	if cmd := s.SaveCmd(t.Context(), "m", "build", 0); cmd != nil {
		t.Fatal("no store and no history must not save")
	}
}

func TestRuntime_CompactCmd_NilOnEmpty(t *testing.T) {
	t.Parallel()

	s := &Runtime{}
	if cmd := s.CompactCmd(t.Context(), nil, "m", 0); cmd != nil {
		t.Fatal("empty history must not compact")
	}
}

func TestStats_SumTokensAndCostUsage(t *testing.T) {
	t.Parallel()
	s := Stats{InputTokens: 10, OutputTokens: 3, CacheReadTokens: 2, CacheWriteTokens: 1}
	if s.SumTokens() != 16 {
		t.Fatalf("SumTokens = %d, want 16", s.SumTokens())
	}
	u := s.CostUsage()
	if u.InputTokens != 10 || u.OutputTokens != 3 || u.CacheReadTokens != 2 || u.CacheWriteTokens != 1 {
		t.Fatalf("CostUsage = %+v", u)
	}
}
