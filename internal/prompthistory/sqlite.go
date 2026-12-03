package prompthistory

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const schema = `
CREATE TABLE IF NOT EXISTS prompt_history (
    id         TEXT    PRIMARY KEY,
    text       TEXT    NOT NULL,
    cwd        TEXT    NOT NULL DEFAULT '',
    session_id TEXT    NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS prompt_history_cwd_created
    ON prompt_history (cwd, created_at DESC);
CREATE INDEX IF NOT EXISTS prompt_history_created
    ON prompt_history (created_at DESC);
`

type sqliteStore struct {
	db *sql.DB
}

func openSQLite(ctx context.Context, path string) (*sqliteStore, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("prompt history sqlite: create directory: %w", err)
	}

	dsn := path + "?_journal=WAL&_timeout=5000"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("prompt history sqlite: open %s: %w", path, err)
	}
	db.SetMaxOpenConns(1)

	if err := migrateSQLite(ctx, db); err != nil {
		_ = db.Close() // discard so migrate error is returned
		return nil, err
	}
	_ = os.Chmod(path, 0o600)

	return &sqliteStore{db: db}, nil
}

// Append implements Store.
func (s *sqliteStore) Append(ctx context.Context, e *Entry) error {
	if e == nil {
		return nil
	}
	text := strings.TrimSpace(e.Text)
	if text == "" {
		return nil
	}

	var lastText string
	err := s.db.QueryRowContext(ctx, `
		SELECT text FROM prompt_history
		WHERE cwd = ?
		ORDER BY created_at DESC
		LIMIT 1`, e.CWD).Scan(&lastText)
	if err == nil && lastText == text {
		return nil // consecutive dedupe for this cwd
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("prompt history sqlite: read last: %w", err)
	}

	if e.ID == "" {
		e.ID = newID()
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now()
	}
	e.Text = text

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO prompt_history (id, text, cwd, session_id, created_at)
		VALUES (?, ?, ?, ?, ?)`,
		e.ID, e.Text, e.CWD, e.SessionID, e.CreatedAt.UnixMilli(),
	)
	if err != nil {
		return fmt.Errorf("prompt history sqlite: append: %w", err)
	}
	return nil
}

// List implements Store.
func (s *sqliteStore) List(ctx context.Context, opts ListOptions) ([]Entry, error) {
	var (
		args  []any
		where []string
	)
	if opts.CWD != "" {
		where = append(where, "cwd = ?")
		args = append(args, opts.CWD)
	}
	if q := strings.TrimSpace(opts.Query); q != "" {
		where = append(where, "LOWER(text) LIKE ?")
		args = append(args, "%"+strings.ToLower(q)+"%")
	}

	query := `SELECT id, text, cwd, session_id, created_at FROM prompt_history`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ") //nolint:gosec // G202: clauses are static placeholders; values are bound
	}
	query += " ORDER BY created_at DESC, rowid DESC"
	if opts.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, opts.Limit)
		if opts.Offset > 0 {
			query += " OFFSET ?"
			args = append(args, opts.Offset)
		}
	} else if opts.Offset > 0 {
		query += " LIMIT -1 OFFSET ?"
		args = append(args, opts.Offset)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("prompt history sqlite: list: %w", err)
	}
	defer func() { _ = rows.Close() }() // rows; close error is not actionable

	var out []Entry
	for rows.Next() {
		var (
			e  Entry
			ts int64
		)
		if err := rows.Scan(&e.ID, &e.Text, &e.CWD, &e.SessionID, &ts); err != nil {
			return nil, fmt.Errorf("prompt history sqlite: scan: %w", err)
		}
		e.CreatedAt = time.UnixMilli(ts)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("prompt history sqlite: rows: %w", err)
	}
	return out, nil
}

// Trim implements Store.
func (s *sqliteStore) Trim(ctx context.Context, maxEntries int) error {
	if maxEntries <= 0 {
		return nil
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM prompt_history`).Scan(&n); err != nil {
		return fmt.Errorf("prompt history sqlite: count: %w", err)
	}
	if n <= maxEntries {
		return nil
	}
	drop := n - maxEntries
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM prompt_history WHERE id IN (
			SELECT id FROM prompt_history
			ORDER BY created_at ASC, rowid ASC
			LIMIT ?
		)`, drop)
	if err != nil {
		return fmt.Errorf("prompt history sqlite: trim: %w", err)
	}
	return nil
}

// Close implements Store.
func (s *sqliteStore) Close() error {
	if err := s.db.Close(); err != nil {
		return fmt.Errorf("prompt history sqlite: close: %w", err)
	}
	return nil
}
