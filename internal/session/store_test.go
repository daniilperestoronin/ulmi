package session_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

// ── Helpers ───────────────────────────────────────────────────────────────────

func newSession(title string) *session.Session {
	return &session.Session{
		Title: title,
		Model: "ollama/qwen3",
		Agent: "build",
		Messages: []llm.Message{
			{Role: llm.RoleUser, Content: "Hello"},
			{Role: llm.RoleAssistant, Content: "Hi"},
		},
		InputTokens:  100,
		OutputTokens: 50,
	}
}

// runStoreSuite runs the same CRUD + filter + ordering tests against any Store
// implementation, enabling the same test body to cover both backends.
func runStoreSuite(t *testing.T, store session.Store) {
	t.Helper()
	ctx := context.Background()

	// ── Create ────────────────────────────────────────────────────────────────
	s1 := newSession("First Session")
	if err := store.Save(ctx, s1); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if s1.ID == "" {
		t.Error("Save should assign a non-empty ID")
	}
	if s1.CreatedAt.IsZero() {
		t.Error("Save should set CreatedAt")
	}
	if s1.UpdatedAt.IsZero() {
		t.Error("Save should set UpdatedAt")
	}

	// ── Load ──────────────────────────────────────────────────────────────────
	loaded, err := store.Load(ctx, s1.ID)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if loaded.Title != s1.Title {
		t.Errorf("title = %q; want %q", loaded.Title, s1.Title)
	}
	if len(loaded.Messages) != 2 {
		t.Errorf("message count = %d; want 2", len(loaded.Messages))
	}
	if loaded.InputTokens != 100 {
		t.Errorf("input_tokens = %d; want 100", loaded.InputTokens)
	}

	// ── Update ────────────────────────────────────────────────────────────────
	s1.Title = "Renamed Session"
	if err := store.Save(ctx, s1); err != nil {
		t.Fatalf("Save (update): %v", err)
	}
	reloaded, err := store.Load(ctx, s1.ID)
	if err != nil {
		t.Fatalf("Load after update: %v", err)
	}
	if reloaded.Title != "Renamed Session" {
		t.Errorf("updated title = %q; want Renamed Session", reloaded.Title)
	}

	// ── List ordering ─────────────────────────────────────────────────────────
	// Sleep briefly so UpdatedAt values differ.
	time.Sleep(2 * time.Millisecond)
	s2 := newSession("Second Session")
	if err := store.Save(ctx, s2); err != nil {
		t.Fatalf("Save s2: %v", err)
	}

	all, err := store.List(ctx, session.ListOptions{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(all) < 2 {
		t.Errorf("list count = %d; want >= 2", len(all))
	}
	if len(all) >= 2 && all[0].UpdatedAt.Before(all[1].UpdatedAt) {
		t.Error("List should order by UpdatedAt DESC")
	}

	// ── Search / filter ───────────────────────────────────────────────────────
	filtered, err := store.List(ctx, session.ListOptions{Search: "Second"})
	if err != nil {
		t.Fatalf("List (search): %v", err)
	}
	if len(filtered) != 1 {
		t.Errorf("search count = %d; want 1", len(filtered))
	}
	if len(filtered) == 1 && !strings.Contains(filtered[0].Title, "Second") {
		t.Errorf("search returned unexpected title %q", filtered[0].Title)
	}

	// ── Limit / offset ────────────────────────────────────────────────────────
	s3 := newSession("Third Session")
	_ = store.Save(ctx, s3)

	limited, err := store.List(ctx, session.ListOptions{Limit: 1})
	if err != nil {
		t.Fatalf("List (limit): %v", err)
	}
	if len(limited) != 1 {
		t.Errorf("limit=1 returned %d sessions", len(limited))
	}

	page2, err := store.List(ctx, session.ListOptions{Limit: 1, Offset: 1})
	if err != nil {
		t.Fatalf("List (offset): %v", err)
	}
	if len(page2) != 1 {
		t.Errorf("offset=1 limit=1 returned %d sessions", len(page2))
	}
	if len(limited) == 1 && len(page2) == 1 && limited[0].ID == page2[0].ID {
		t.Error("offset should return a different session than the first page")
	}

	// ── Delete ────────────────────────────────────────────────────────────────
	if err := store.Delete(ctx, s1.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	_, err = store.Load(ctx, s1.ID)
	if !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Load after Delete should return ErrNotFound; got %v", err)
	}

	// Deleting a nonexistent session must return ErrNotFound.
	if err := store.Delete(ctx, "nonexistent-id"); !errors.Is(err, session.ErrNotFound) {
		t.Errorf("Delete nonexistent should return ErrNotFound; got %v", err)
	}
}

// ── SQLite backend ────────────────────────────────────────────────────────────

func TestSQLiteStore(t *testing.T) {
	store, err := session.OpenContext(t.Context(), config.SessionsConfig{
		Storage: "sqlite",
		Path:    t.TempDir() + "/sessions.db",
	})
	if err != nil {
		t.Fatalf("Open SQLite: %v", err)
	}
	defer func() { _ = store.Close() }()
	runStoreSuite(t, store)
}

// ── JSON backend ──────────────────────────────────────────────────────────────

func TestJSONStore(t *testing.T) {
	store, err := session.OpenContext(t.Context(), config.SessionsConfig{
		Storage: "json",
		Path:    t.TempDir() + "/sessions",
	})
	if err != nil {
		t.Fatalf("Open JSON: %v", err)
	}
	defer func() { _ = store.Close() }()
	runStoreSuite(t, store)
}

// ── Session helpers ───────────────────────────────────────────────────────────

func TestMessagesJSON_NilIsEmptyArray(t *testing.T) {
	s := &session.Session{}
	got, err := s.MessagesJSON()
	if err != nil {
		t.Fatalf("MessagesJSON: %v", err)
	}
	if string(got) != "[]" {
		t.Errorf("MessagesJSON() = %s; want []", got)
	}
}

func TestGenerateTitle_UsesFirstUserMessage(t *testing.T) {
	s := &session.Session{
		CreatedAt: time.Now(),
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "You are an assistant"},
			{Role: llm.RoleUser, Content: "Implement binary search"},
		},
	}
	if got := s.GenerateTitle(); got != "Implement binary search" {
		t.Errorf("title = %q; want %q", got, "Implement binary search")
	}
}

func TestGenerateTitle_SkipsSlashCommands(t *testing.T) {
	s := &session.Session{
		CreatedAt: time.Now(),
		Messages: []llm.Message{
			{Role: llm.RoleUser, Content: "/help"},
			{Role: llm.RoleUser, Content: "Fix the bug in main.go"},
		},
	}
	if got := s.GenerateTitle(); got != "Fix the bug in main.go" {
		t.Errorf("title = %q; want %q", got, "Fix the bug in main.go")
	}
}

func TestGenerateTitle_Truncates(t *testing.T) {
	long := "This is an extremely long first message that should be truncated because it exceeds the 60-rune limit"
	s := &session.Session{
		CreatedAt: time.Now(),
		Messages:  []llm.Message{{Role: llm.RoleUser, Content: long}},
	}
	title := s.GenerateTitle()
	if len([]rune(title)) > 60 {
		t.Errorf("title length %d > 60 runes", len([]rune(title)))
	}
}

func TestGenerateTitle_FallbackWhenNoUserMessage(t *testing.T) {
	s := &session.Session{
		CreatedAt: time.Date(2025, 1, 15, 10, 30, 0, 0, time.UTC),
	}
	title := s.GenerateTitle()
	if !strings.Contains(title, "2025") {
		t.Errorf("fallback title should contain the year, got %q", title)
	}
}

func TestMessageCount_ExcludesSystem(t *testing.T) {
	s := &session.Session{Messages: []llm.Message{
		{Role: llm.RoleSystem, Content: "sys"},
		{Role: llm.RoleUser, Content: "user"},
		{Role: llm.RoleAssistant, Content: "asst"},
	}}
	if got := s.MessageCount(); got != 2 {
		t.Errorf("MessageCount = %d; want 2", got)
	}
}

func TestNewID_Unique(t *testing.T) {
	seen := make(map[string]bool, 1000)
	for range 1000 {
		id := session.NewID()
		if seen[id] {
			t.Fatalf("duplicate ID: %s", id)
		}
		seen[id] = true
	}
}

func TestNewID_Format(t *testing.T) {
	id := session.NewID()
	// UUID v4 format: xxxxxxxx-xxxx-4xxx-xxxx-xxxxxxxxxxxx (36 chars)
	if len(id) != 36 {
		t.Errorf("ID length = %d; want 36", len(id))
	}
}

// TestOpen_ExpandsTildePath verifies that a path beginning with "~/" is resolved
// to the user's home directory, not treated as a CWD-relative segment.
func TestOpen_ExpandsTildePath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("cannot determine home dir: %v", err)
	}

	// Use a subdirectory inside t.TempDir so the test is hermetic and does not
	// pollute the real ~/.local/share/ulmi tree.
	tmp := t.TempDir()
	rel, err := filepath.Rel(home, tmp)
	if err != nil || strings.HasPrefix(rel, "..") {
		// TempDir is not under home – construct a fake $HOME instead.
		t.Setenv("HOME", tmp)
		t.Setenv("USERPROFILE", tmp)
		home = tmp
		rel = "ulmi-test-sessions.db"
	}

	tildePath := filepath.Join("~/", rel, "sessions.db")

	store, err := session.OpenContext(t.Context(), config.SessionsConfig{
		Storage: "sqlite",
		Path:    tildePath,
	})
	if err != nil {
		t.Fatalf("Open with tilde path: %v", err)
	}
	defer func() { _ = store.Close() }()

	// The DB file must exist under home, not as a literal "~" dir in CWD.
	expected := filepath.Join(home, rel, "sessions.db")
	if _, statErr := os.Stat(expected); statErr != nil {
		t.Errorf("expected DB at %s, stat failed: %v", expected, statErr)
	}

	// There must be no "~" directory created relative to CWD.
	cwd, _ := os.Getwd()
	tildeDir := filepath.Join(cwd, "~")
	if _, statErr := os.Stat(tildeDir); statErr == nil {
		t.Errorf("literal '~' directory was created at %s – tilde was not expanded", tildeDir)
	}
}

func TestOpenContext_Canceled(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := session.OpenContext(ctx, config.SessionsConfig{
		Storage: "sqlite",
		Path:    filepath.Join(t.TempDir(), "sessions.db"),
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("OpenContext: %v, want context.Canceled", err)
	}
}
