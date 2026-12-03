package session_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

func TestStore_PersistsTurnsAndCacheTokens(t *testing.T) {
	t.Parallel()
	for _, backend := range []string{"sqlite", "json"} {
		t.Run(backend, func(t *testing.T) {
			dir := t.TempDir()
			var (
				store session.Store
				err   error
			)
			switch backend {
			case "sqlite":
				store, err = session.OpenContext(t.Context(), config.SessionsConfig{
					Storage: "sqlite",
					Path:    filepath.Join(dir, "sessions.db"),
				})
			case "json":
				store, err = session.OpenContext(t.Context(), config.SessionsConfig{
					Storage: "json",
					Path:    filepath.Join(dir, "sessions"),
				})
			}
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			t.Cleanup(func() { _ = store.Close() })

			ctx := context.Background()
			sess := &session.Session{
				Title:            "usage",
				Model:            "anthropic/claude-sonnet-4-5",
				Agent:            "build",
				Messages:         []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
				InputTokens:      100,
				OutputTokens:     40,
				CacheReadTokens:  80,
				CacheWriteTokens: 20,
				Cost:             0.05,
				Turns: []session.TurnRecord{{
					Model:            "anthropic/claude-sonnet-4-5",
					InputTokens:      100,
					OutputTokens:     40,
					CacheReadTokens:  80,
					CacheWriteTokens: 20,
					Cost:             0.05,
					APICalls:         2,
				}},
			}
			if err := store.Save(ctx, sess); err != nil {
				t.Fatalf("Save: %v", err)
			}
			loaded, err := store.Load(ctx, sess.ID)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if loaded.CacheReadTokens != 80 || loaded.CacheWriteTokens != 20 {
				t.Errorf("cache tokens: read=%d write=%d", loaded.CacheReadTokens, loaded.CacheWriteTokens)
			}
			if len(loaded.Turns) != 1 {
				t.Fatalf("turns len = %d, want 1", len(loaded.Turns))
			}
			tr := loaded.Turns[0]
			if tr.APICalls != 2 || tr.InputTokens != 100 || tr.CacheReadTokens != 80 || tr.Cost != 0.05 {
				t.Errorf("turn: %+v", tr)
			}
		})
	}
}

func TestFork_CopiesCacheAndTurns(t *testing.T) {
	src := &session.Session{
		Title:            "src",
		InputTokens:      10,
		OutputTokens:     5,
		CacheReadTokens:  7,
		CacheWriteTokens: 3,
		Cost:             0.01,
		Turns: []session.TurnRecord{{
			InputTokens: 10, OutputTokens: 5, Cost: 0.01, APICalls: 1,
		}},
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "x"}},
	}
	forked := session.Fork(src, "forked")
	if forked.CacheReadTokens != 7 || forked.CacheWriteTokens != 3 {
		t.Errorf("cache not copied: %+v", forked)
	}
	if len(forked.Turns) != 1 || forked.Turns[0].APICalls != 1 {
		t.Errorf("turns not copied: %+v", forked.Turns)
	}
	forked.Turns[0].APICalls = 99
	if src.Turns[0].APICalls != 1 {
		t.Error("fork turns share backing array with source")
	}
}
