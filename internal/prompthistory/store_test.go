package prompthistory_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/prompthistory"
)

func openTestStore(t *testing.T) prompthistory.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "prompt-history.db")
	store, err := prompthistory.OpenContext(t.Context(), config.PromptHistoryConfig{
		Enabled: boolPtr(true),
		Storage: "sqlite",
		Path:    path,
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func boolPtr(v bool) *bool { return &v }

func TestStore_AppendListDedupe(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	for _, text := range []string{"one", "one", "two", ""} {
		if err := store.Append(ctx, &prompthistory.Entry{Text: text, CWD: "/proj"}); err != nil {
			t.Fatalf("append %q: %v", text, err)
		}
	}

	entries, err := store.List(ctx, prompthistory.ListOptions{CWD: "/proj"})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("len=%d, want 2", len(entries))
	}
	if entries[0].Text != "two" || entries[1].Text != "one" {
		t.Fatalf("got %#v", entries)
	}
}

func TestStore_CWDFilterAndQuery(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	_ = store.Append(ctx, &prompthistory.Entry{Text: "fix auth", CWD: "/a"})
	_ = store.Append(ctx, &prompthistory.Entry{Text: "fix login", CWD: "/b"})
	_ = store.Append(ctx, &prompthistory.Entry{Text: "refactor auth", CWD: "/a"})

	a, err := store.List(ctx, prompthistory.ListOptions{CWD: "/a"})
	if err != nil {
		t.Fatalf("list a: %v", err)
	}
	if len(a) != 2 {
		t.Fatalf("cwd /a: len=%d, want 2", len(a))
	}

	q, err := store.List(ctx, prompthistory.ListOptions{CWD: "/a", Query: "AUTH"})
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(q) != 2 {
		t.Fatalf("query auth: len=%d, want 2", len(q))
	}
}

func TestStore_Trim(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		text := string(rune('a' + i))
		if err := store.Append(ctx, &prompthistory.Entry{Text: text, CWD: "/p"}); err != nil {
			t.Fatalf("append: %v", err)
		}
	}
	if err := store.Trim(ctx, 2); err != nil {
		t.Fatalf("trim: %v", err)
	}
	entries, err := store.List(ctx, prompthistory.ListOptions{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("len=%d, want 2", len(entries))
	}
	if entries[0].Text != "e" || entries[1].Text != "d" {
		t.Fatalf("want newest e,d; got %q,%q", entries[0].Text, entries[1].Text)
	}
}

func TestOpen_Disabled(t *testing.T) {
	store, err := prompthistory.OpenContext(t.Context(), config.PromptHistoryConfig{Enabled: boolPtr(false)})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = store.Close() }()
	if err := store.Append(context.Background(), &prompthistory.Entry{Text: "x"}); err != nil {
		t.Fatalf("append: %v", err)
	}
	entries, err := store.List(context.Background(), prompthistory.ListOptions{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("disabled store should be empty, got %d", len(entries))
	}
}

func TestOpenContext_Canceled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := prompthistory.OpenContext(ctx, config.PromptHistoryConfig{
		Enabled: boolPtr(true),
		Storage: "sqlite",
		Path:    filepath.Join(t.TempDir(), "prompt-history.db"),
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("OpenContext: %v, want context.Canceled", err)
	}
}
