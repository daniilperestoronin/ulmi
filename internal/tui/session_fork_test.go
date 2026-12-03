package tui_test

import (
	"context"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/tui"
)

type recordingStore struct {
	got []context.Context
}

func (s *recordingStore) Save(ctx context.Context, _ *session.Session) error {
	s.got = append(s.got, ctx)
	return nil
}

func (s *recordingStore) Load(context.Context, string) (*session.Session, error) {
	return nil, session.ErrNotFound
}

func (s *recordingStore) List(context.Context, session.ListOptions) ([]*session.Session, error) {
	return nil, nil
}

func (s *recordingStore) Delete(context.Context, string) error { return session.ErrNotFound }

func (s *recordingStore) Close() error { return nil }

func TestHasForkableHistory(t *testing.T) {
	tests := []struct {
		name    string
		history []llm.Message
		want    bool
	}{
		{
			name:    "empty",
			history: nil,
			want:    false,
		},
		{
			name:    "system only",
			history: []llm.Message{{Role: llm.RoleSystem, Content: "you are helpful"}},
			want:    false,
		},
		{
			name: "user message",
			history: []llm.Message{
				{Role: llm.RoleSystem, Content: "sys"},
				{Role: llm.RoleUser, Content: "hello"},
			},
			want: true,
		},
		{
			name:    "blank user",
			history: []llm.Message{{Role: llm.RoleUser, Content: "   "}},
			want:    false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tui.HasForkableHistoryForTest(tt.history); got != tt.want {
				t.Errorf("hasForkableHistory = %v; want %v", got, tt.want)
			}
		})
	}
}

func TestApp_Fork_SaveUsesAppContext(t *testing.T) {
	store := &recordingStore{}
	app := tui.New(&mockProvider{id: "mock"}, "mock/model", nil,
		tui.WithSessionStore(store),
		tui.WithSession(&session.Session{
			ID:    "src",
			Title: "src",
			Messages: []llm.Message{
				{Role: llm.RoleUser, Content: "hello"},
			},
		}),
	)
	want := app.Context()
	_, _ = tui.HandleForkSlashForTest(app)
	if len(store.got) != 2 {
		t.Fatalf("saves = %d, want 2 (source + fork)", len(store.got))
	}
	for i, got := range store.got {
		if got != want {
			t.Errorf("save[%d] context is not App.Context()", i)
		}
	}
}
