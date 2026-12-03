package tui

import (
	"context"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

// SessionRuntime tests sit next to the type. Constructors are unexported, so
// these stay package tui. Runtime methods do not construct App; handleNew
// is an App-level check that the view follows a session reset.

func TestSessionRuntime_ResetKeepingSystem(t *testing.T) {
	t.Parallel()

	s := &SessionRuntime{
		History: []llm.Message{
			{Role: llm.RoleSystem, Content: "sys"},
			{Role: llm.RoleUser, Content: "hi"},
		},
		ID:    "abc",
		Title: "t",
		Goal:  "g",
		Stats: sessionStats{InputTokens: 9},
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

	empty := &SessionRuntime{History: []llm.Message{{Role: llm.RoleUser, Content: "x"}}}
	empty.ResetKeepingSystem()
	if empty.History != nil {
		t.Fatalf("non-system history should clear, got %#v", empty.History)
	}
}

func TestSessionRuntime_LoadFrom(t *testing.T) {
	t.Parallel()

	s := &SessionRuntime{Goal: "keep-me-not"}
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

func TestSessionRuntime_ApplySystem(t *testing.T) {
	t.Parallel()

	s := &SessionRuntime{History: []llm.Message{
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

func TestSessionRuntime_SaveCmd_NilWhenNothingToSave(t *testing.T) {
	t.Parallel()

	s := &SessionRuntime{}
	if cmd := s.SaveCmd(t.Context(), "m", "build", 0); cmd != nil {
		t.Fatal("empty runtime must not save")
	}
	s.ID = "x"
	if cmd := s.SaveCmd(t.Context(), "m", "build", 0); cmd != nil {
		t.Fatal("no store and no history must not save")
	}
}

func TestSessionRuntime_CanFork(t *testing.T) {
	t.Parallel()

	s := &SessionRuntime{History: []llm.Message{{Role: llm.RoleSystem, Content: "sys"}}}
	if s.CanFork() {
		t.Fatal("system-only history is not forkable")
	}
	s.History = append(s.History, llm.Message{Role: llm.RoleUser, Content: "hi"})
	if !s.CanFork() {
		t.Fatal("user message should be forkable")
	}
}

func TestSessionRuntime_BuildForPersist_AssignsID(t *testing.T) {
	t.Parallel()

	s := &SessionRuntime{History: []llm.Message{{Role: llm.RoleUser, Content: "hello world"}}}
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

func TestSessionRuntime_CompactCmd_NilOnEmpty(t *testing.T) {
	t.Parallel()

	s := &SessionRuntime{}
	if cmd := s.CompactCmd(context.Background(), nil, "m", 0); cmd != nil {
		t.Fatal("empty history must not compact")
	}
}

func TestApp_New_AllocatesSess(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	if app.sess == nil {
		t.Fatal("New must allocate sess")
	}
}

func TestApp_HandleNew_ResetsSessionRuntime(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.sess.History = []llm.Message{
		{Role: llm.RoleSystem, Content: "sys"},
		{Role: llm.RoleUser, Content: "hi"},
	}
	app.sess.ID = "old"
	app.sess.Goal = "g"
	app.chat.AddMessage("user", "hi")

	m, _ := handleNew(app)
	got := m.(App)
	if got.sess.ID != "" || got.sess.Goal != "" {
		t.Fatal("handleNew must clear session identity")
	}
	if len(got.sess.History) == 0 {
		t.Fatal("handleNew reapplies the system prompt")
	}
	if got.sess.History[0].Role != llm.RoleSystem {
		t.Fatalf("leading role = %s", got.sess.History[0].Role)
	}
}

type memStore struct {
	saved   []*session.Session
	ctxs    []context.Context
	listed  []*session.Session
	listErr error
	loaded  *session.Session
	loadErr error
}

func (m *memStore) Save(ctx context.Context, s *session.Session) error {
	m.saved = append(m.saved, s)
	m.ctxs = append(m.ctxs, ctx)
	return nil
}
func (m *memStore) Load(context.Context, string) (*session.Session, error) {
	if m.loadErr != nil {
		return nil, m.loadErr
	}
	if m.loaded != nil {
		return m.loaded, nil
	}
	return nil, session.ErrNotFound
}
func (m *memStore) List(context.Context, session.ListOptions) ([]*session.Session, error) {
	if m.listErr != nil {
		return nil, m.listErr
	}
	return m.listed, nil
}
func (m *memStore) Delete(context.Context, string) error { return session.ErrNotFound }
func (m *memStore) Close() error                         { return nil }

func TestSessionRuntime_SaveCmd_Persists(t *testing.T) {
	store := &memStore{}
	s := &SessionRuntime{
		ID:      "sid",
		Title:   "t",
		History: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
		Store:   store,
	}
	ctx := t.Context()
	cmd := s.SaveCmd(ctx, "m", "build", 0.25)
	if cmd == nil {
		t.Fatal("expected save cmd")
	}
	msg := cmd()
	saved, ok := msg.(sessionSavedMsg)
	if !ok || saved.Err != nil {
		t.Fatalf("msg = %#v", msg)
	}
	if len(store.saved) != 1 || store.saved[0].ID != "sid" || store.saved[0].Cost != 0.25 {
		t.Fatalf("saved = %#v", store.saved)
	}
	if len(store.ctxs) != 1 {
		t.Fatalf("save ctxs = %d, want 1", len(store.ctxs))
	}
	if store.ctxs[0] != ctx {
		t.Fatal("Save must receive the caller context unchanged")
	}
}
