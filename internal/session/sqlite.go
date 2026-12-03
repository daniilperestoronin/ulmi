package session

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// schema is the current sessions DDL. CREATE IF NOT EXISTS is step 1 of
// migrateSQLite; older files pick up missing columns in the same step.
const schema = `
CREATE TABLE IF NOT EXISTS sessions (
    id            TEXT    PRIMARY KEY,
    title         TEXT    NOT NULL DEFAULT '',
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    model         TEXT    NOT NULL DEFAULT '',
    agent         TEXT    NOT NULL DEFAULT '',
    messages      TEXT    NOT NULL DEFAULT '[]',
    input_tokens       INTEGER NOT NULL DEFAULT 0,
    output_tokens      INTEGER NOT NULL DEFAULT 0,
    cache_read_tokens  INTEGER NOT NULL DEFAULT 0,
    cache_write_tokens INTEGER NOT NULL DEFAULT 0,
    tool_calls         INTEGER NOT NULL DEFAULT 0,
    cost               REAL    NOT NULL DEFAULT 0,
    turns_json         TEXT    NOT NULL DEFAULT '[]'
);
CREATE INDEX IF NOT EXISTS sessions_updated_at ON sessions (updated_at DESC);
`

type sqliteStore struct {
	db *sql.DB
}

// openSQLite opens (or creates) a SQLite database at path.
func openSQLite(ctx context.Context, path string) (*sqliteStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("sqlite: create directory: %w", err)
	}

	// WAL mode + 5-second busy timeout for robustness.
	dsn := path + "?_journal=WAL&_timeout=5000"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("sqlite: open %s: %w", path, err)
	}
	// One connection avoids "database is locked" on SQLite.
	db.SetMaxOpenConns(1)

	if err := migrateSQLite(ctx, db); err != nil {
		_ = db.Close() // discard so migrate error is returned
		return nil, err
	}
	return &sqliteStore{db: db}, nil
}

// Save implements Store. When sess.ID is empty a new UUID is assigned.
func (s *sqliteStore) Save(ctx context.Context, sess *Session) error {
	if sess.ID == "" {
		sess.ID = NewID()
	}
	now := time.Now()
	if sess.CreatedAt.IsZero() {
		sess.CreatedAt = now
	}
	sess.UpdatedAt = now

	msgs, err := sess.MessagesJSON()
	if err != nil {
		return fmt.Errorf("sqlite: marshal messages: %w", err)
	}
	if sess.Messages == nil {
		msgs = []byte("[]")
	}
	turnsJSON, err := json.Marshal(sess.Turns)
	if err != nil {
		return fmt.Errorf("sqlite: marshal turns: %w", err)
	}
	if sess.Turns == nil {
		turnsJSON = []byte("[]")
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO sessions
			(id, title, created_at, updated_at, model, agent, messages,
			 input_tokens, output_tokens, cache_read_tokens, cache_write_tokens,
			 tool_calls, cost, turns_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title=excluded.title,
			updated_at=excluded.updated_at,
			model=excluded.model,
			agent=excluded.agent,
			messages=excluded.messages,
			input_tokens=excluded.input_tokens,
			output_tokens=excluded.output_tokens,
			cache_read_tokens=excluded.cache_read_tokens,
			cache_write_tokens=excluded.cache_write_tokens,
			tool_calls=excluded.tool_calls,
			cost=excluded.cost,
			turns_json=excluded.turns_json`,
		sess.ID, sess.Title,
		sess.CreatedAt.Unix(), sess.UpdatedAt.Unix(),
		sess.Model, sess.Agent, string(msgs),
		sess.InputTokens, sess.OutputTokens,
		sess.CacheReadTokens, sess.CacheWriteTokens,
		sess.ToolCalls, sess.Cost,
		string(turnsJSON),
	)
	if err != nil {
		return fmt.Errorf("sqlite: save: %w", err)
	}
	return nil
}

// Load implements Store. It returns ErrNotFound when no such session exists.
func (s *sqliteStore) Load(ctx context.Context, id string) (*Session, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, title, created_at, updated_at, model, agent, messages,
		       input_tokens, output_tokens, cache_read_tokens, cache_write_tokens,
		       tool_calls, cost, turns_json
		FROM sessions WHERE id = ?`, id)
	sess, err := scanSession(row.Scan)
	if err != nil {
		return nil, err
	}
	return sess, nil
}

// List implements Store. Sessions are ordered by UpdatedAt descending.
func (s *sqliteStore) List(ctx context.Context, opts ListOptions) ([]*Session, error) {
	var (
		sb   strings.Builder
		args []any
	)
	sb.WriteString(`
		SELECT id, title, created_at, updated_at, model, agent, messages,
		       input_tokens, output_tokens, cache_read_tokens, cache_write_tokens,
		       tool_calls, cost, turns_json
		FROM sessions`)

	if opts.Search != "" {
		sb.WriteString(" WHERE title LIKE ? ESCAPE '\\'")
		like := "%" + strings.ReplaceAll(opts.Search, "%", `\%`) + "%"
		args = append(args, like)
	}
	sb.WriteString(" ORDER BY updated_at DESC")

	if opts.Limit > 0 {
		sb.WriteString(" LIMIT ?")
		args = append(args, opts.Limit)
	}
	if opts.Offset > 0 {
		sb.WriteString(" OFFSET ?")
		args = append(args, opts.Offset)
	}

	rows, err := s.db.QueryContext(ctx, sb.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list: %w", err)
	}
	defer func() { _ = rows.Close() }() // rows; close error is not actionable

	sessions := []*Session{}
	for rows.Next() {
		sess, err := scanSession(rows.Scan)
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, sess)
	}
	return sessions, rows.Err()
}

// Delete implements Store. It returns ErrNotFound when the session does not exist.
func (s *sqliteStore) Delete(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("sqlite: delete: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Close implements Store and closes the SQLite handle.
func (s *sqliteStore) Close() error { return s.db.Close() }

// scanSession reads one session row using the provided scan function.
func scanSession(scan func(...any) error) (*Session, error) {
	var (
		sess         Session
		createdUnix  int64
		updatedUnix  int64
		messagesJSON string
		turnsJSON    string
	)
	err := scan(
		&sess.ID, &sess.Title,
		&createdUnix, &updatedUnix,
		&sess.Model, &sess.Agent, &messagesJSON,
		&sess.InputTokens, &sess.OutputTokens,
		&sess.CacheReadTokens, &sess.CacheWriteTokens,
		&sess.ToolCalls, &sess.Cost,
		&turnsJSON,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("sqlite: scan: %w", err)
	}
	sess.CreatedAt = time.Unix(createdUnix, 0)
	sess.UpdatedAt = time.Unix(updatedUnix, 0)
	if err := sess.SetMessagesFromJSON([]byte(messagesJSON)); err != nil {
		return nil, fmt.Errorf("sqlite: parse messages: %w", err)
	}
	if turnsJSON != "" && turnsJSON != "[]" {
		if err := json.Unmarshal([]byte(turnsJSON), &sess.Turns); err != nil {
			return nil, fmt.Errorf("sqlite: parse turns: %w", err)
		}
	}
	return &sess, nil
}
