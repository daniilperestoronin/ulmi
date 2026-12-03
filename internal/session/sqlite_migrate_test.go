package session_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/session"

	_ "modernc.org/sqlite"
)

const legacySessionsDDL = `
CREATE TABLE sessions (
    id            TEXT    PRIMARY KEY,
    title         TEXT    NOT NULL DEFAULT '',
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    model         TEXT    NOT NULL DEFAULT '',
    agent         TEXT    NOT NULL DEFAULT '',
    messages      TEXT    NOT NULL DEFAULT '[]',
    input_tokens  INTEGER NOT NULL DEFAULT 0,
    output_tokens INTEGER NOT NULL DEFAULT 0,
    tool_calls    INTEGER NOT NULL DEFAULT 0,
    cost          REAL    NOT NULL DEFAULT 0
);
`

const sessionsV1DDL = `
CREATE TABLE sessions (
    id                 TEXT    PRIMARY KEY,
    title              TEXT    NOT NULL DEFAULT '',
    created_at         INTEGER NOT NULL,
    updated_at         INTEGER NOT NULL,
    model              TEXT    NOT NULL DEFAULT '',
    agent              TEXT    NOT NULL DEFAULT '',
    messages           TEXT    NOT NULL DEFAULT '[]',
    input_tokens       INTEGER NOT NULL DEFAULT 0,
    output_tokens      INTEGER NOT NULL DEFAULT 0,
    cache_read_tokens  INTEGER NOT NULL DEFAULT 0,
    cache_write_tokens INTEGER NOT NULL DEFAULT 0,
    tool_calls         INTEGER NOT NULL DEFAULT 0,
    cost               REAL    NOT NULL DEFAULT 0,
    turns_json         TEXT    NOT NULL DEFAULT '[]'
);
CREATE INDEX sessions_updated_at ON sessions (updated_at DESC);
`

func execSQL(t *testing.T, path, ddl string) {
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

func pragmaUserVersion(t *testing.T, path string) int {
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

func tableHasColumn(t *testing.T, path, table, col string) bool {
	t.Helper()
	switch table {
	case "sessions", "subtasks":
	default:
		t.Fatalf("unknown table %q", table)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.QueryContext(context.Background(), "PRAGMA table_info("+table+")")
	if err != nil {
		t.Fatalf("table_info: %v", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var cid, notnull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if name == col {
			return true
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	return false
}

func tableExists(t *testing.T, path, table string) bool {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = db.Close() }()
	var name string
	err = db.QueryRowContext(context.Background(), `SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return false
	}
	if err != nil {
		t.Fatalf("sqlite_master: %v", err)
	}
	return name == table
}

func openAndClose(t *testing.T, path string) {
	t.Helper()
	store, err := session.OpenContext(t.Context(), config.SessionsConfig{Storage: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("session.Open: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestSQLite_Migrate_LegacyV0AddsColumnsAndReachesCurrent(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sessions.db")
	execSQL(t, path, legacySessionsDDL)
	if pragmaUserVersion(t, path) != 0 {
		t.Fatal("seed must start at user_version 0")
	}

	store, err := session.OpenContext(t.Context(), config.SessionsConfig{Storage: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("session.Open: %v", err)
	}
	if err := store.Save(context.Background(), newSession("legacy")); err != nil {
		t.Fatalf("save after migrate: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	if got := pragmaUserVersion(t, path); got != 2 {
		t.Fatalf("user_version=%d, want 2", got)
	}
	for _, col := range []string{"turns_json", "cache_read_tokens", "cache_write_tokens"} {
		if !tableHasColumn(t, path, "sessions", col) {
			t.Fatalf("sessions missing column %s", col)
		}
	}
	if !tableExists(t, path, "subtasks") {
		t.Fatal("subtasks table missing after migrate")
	}
}

func TestSQLite_Migrate_V1ToV2CreatesSubtasks(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sessions.db")
	execSQL(t, path, sessionsV1DDL+`PRAGMA user_version = 1;`)
	if pragmaUserVersion(t, path) != 1 {
		t.Fatal("seed must be user_version 1")
	}
	if tableExists(t, path, "subtasks") {
		t.Fatal("v1 seed must not have subtasks")
	}

	openAndClose(t, path)

	if got := pragmaUserVersion(t, path); got != 2 {
		t.Fatalf("user_version=%d, want 2", got)
	}
	if !tableExists(t, path, "subtasks") {
		t.Fatal("subtasks table missing after v1→v2")
	}
	for _, col := range []string{"parent_job_id", "depth", "history"} {
		if !tableHasColumn(t, path, "subtasks", col) {
			t.Fatalf("subtasks missing column %s", col)
		}
	}
}

func TestSQLite_Migrate_AlreadyCurrentIsNoop(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sessions.db")
	store, err := session.OpenContext(t.Context(), config.SessionsConfig{Storage: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("session.Open: %v", err)
	}
	if err := store.Save(context.Background(), newSession("fresh")); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if got := pragmaUserVersion(t, path); got != 2 {
		t.Fatalf("after first open user_version=%d, want 2", got)
	}

	store, err = session.OpenContext(t.Context(), config.SessionsConfig{Storage: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("reclose: %v", err)
	}
	if got := pragmaUserVersion(t, path); got != 2 {
		t.Fatalf("after reopen user_version=%d, want 2", got)
	}
}

func TestSQLite_Migrate_NewerVersionRejected(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sessions.db")
	execSQL(t, path, sessionsV1DDL+`PRAGMA user_version = 99;`)

	_, err := session.OpenContext(t.Context(), config.SessionsConfig{Storage: "sqlite", Path: path})
	if err == nil {
		t.Fatal("Open must reject newer schema")
	}
}
