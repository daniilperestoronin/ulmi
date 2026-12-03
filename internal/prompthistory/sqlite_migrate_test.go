package prompthistory_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/prompthistory"

	_ "modernc.org/sqlite"
)

func execPromptSQL(t *testing.T, path, ddl string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open seed db: %v", err)
	}
	defer func() { _ = db.Close() }()
	if _, err := db.ExecContext(context.Background(), ddl); err != nil {
		t.Fatalf("seed ddl: %v", err)
	}
}

func promptUserVersion(t *testing.T, path string) int {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()
	var v int
	if err := db.QueryRowContext(context.Background(), "PRAGMA user_version").Scan(&v); err != nil {
		t.Fatalf("user_version: %v", err)
	}
	return v
}

func TestSQLite_Migrate_V0ToV1(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "prompt-history.db")
	execPromptSQL(t, path, `
CREATE TABLE prompt_history (
    id         TEXT    PRIMARY KEY,
    text       TEXT    NOT NULL,
    cwd        TEXT    NOT NULL DEFAULT '',
    session_id TEXT    NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);
`)
	if promptUserVersion(t, path) != 0 {
		t.Fatal("seed must start at user_version 0")
	}

	store, err := prompthistory.OpenContext(t.Context(), config.PromptHistoryConfig{
		Enabled: boolPtr(true),
		Storage: "sqlite",
		Path:    path,
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if got := promptUserVersion(t, path); got != 1 {
		t.Fatalf("user_version=%d, want 1", got)
	}
}

func TestSQLite_Migrate_AlreadyCurrentIsNoop(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "prompt-history.db")
	store, err := prompthistory.OpenContext(t.Context(), config.PromptHistoryConfig{
		Enabled: boolPtr(true),
		Storage: "sqlite",
		Path:    path,
	})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if got := promptUserVersion(t, path); got != 1 {
		t.Fatalf("after first open user_version=%d, want 1", got)
	}

	store, err = prompthistory.OpenContext(t.Context(), config.PromptHistoryConfig{
		Enabled: boolPtr(true),
		Storage: "sqlite",
		Path:    path,
	})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("reclose: %v", err)
	}
	if got := promptUserVersion(t, path); got != 1 {
		t.Fatalf("after reopen user_version=%d, want 1", got)
	}
}

func TestSQLite_Migrate_NewerVersionRejected(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "prompt-history.db")
	execPromptSQL(t, path, `PRAGMA user_version = 9;`)

	_, err := prompthistory.OpenContext(t.Context(), config.PromptHistoryConfig{
		Enabled: boolPtr(true),
		Storage: "sqlite",
		Path:    path,
	})
	if err == nil {
		t.Fatal("Open must reject newer schema")
	}
}
