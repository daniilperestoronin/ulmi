package session

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const subtaskSchema = `
CREATE TABLE IF NOT EXISTS subtasks (
    id            TEXT    PRIMARY KEY,
    description   TEXT    NOT NULL DEFAULT '',
    agent         TEXT    NOT NULL DEFAULT '',
    model         TEXT    NOT NULL DEFAULT '',
    prompt        TEXT    NOT NULL DEFAULT '',
    status        TEXT    NOT NULL DEFAULT 'pending',
    background    INTEGER NOT NULL DEFAULT 0,
    started_at    INTEGER NOT NULL DEFAULT 0,
    finished_at   INTEGER NOT NULL DEFAULT 0,
    result        TEXT    NOT NULL DEFAULT '',
    error         TEXT    NOT NULL DEFAULT '',
    session_id    TEXT    NOT NULL DEFAULT '',
    worktree_path TEXT    NOT NULL DEFAULT '',
    parent_id     TEXT    NOT NULL DEFAULT '',
    parent_job_id TEXT    NOT NULL DEFAULT '',
    depth         INTEGER NOT NULL DEFAULT 0,
    input_tokens  INTEGER NOT NULL DEFAULT 0,
    output_tokens INTEGER NOT NULL DEFAULT 0,
    messages      TEXT    NOT NULL DEFAULT '[]',
    history       TEXT    NOT NULL DEFAULT '[]'
);
CREATE INDEX IF NOT EXISTS subtasks_parent_id ON subtasks (parent_id);
CREATE INDEX IF NOT EXISTS subtasks_started_at ON subtasks (started_at DESC);
`

func (s *sqliteStore) ensureSubtaskSchema(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, subtaskSchema); err != nil {
		return fmt.Errorf("sqlite: apply subtask schema: %w", err)
	}
	return nil
}

// SaveSubtask implements SubtaskStore.
func (s *sqliteStore) SaveSubtask(ctx context.Context, st *Subtask) error {
	if err := s.ensureSubtaskSchema(ctx); err != nil {
		return err
	}
	if st.ID == "" {
		st.ID = NewID()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO subtasks
			(id, description, agent, model, prompt, status, background,
			 started_at, finished_at, result, error, session_id, worktree_path,
			 parent_id, parent_job_id, depth, input_tokens, output_tokens, messages, history)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			description=excluded.description,
			agent=excluded.agent,
			model=excluded.model,
			prompt=excluded.prompt,
			status=excluded.status,
			background=excluded.background,
			started_at=excluded.started_at,
			finished_at=excluded.finished_at,
			result=excluded.result,
			error=excluded.error,
			session_id=excluded.session_id,
			worktree_path=excluded.worktree_path,
			parent_id=excluded.parent_id,
			parent_job_id=excluded.parent_job_id,
			depth=excluded.depth,
			input_tokens=excluded.input_tokens,
			output_tokens=excluded.output_tokens,
			messages=excluded.messages,
			history=excluded.history`,
		st.ID, st.Description, st.Agent, st.Model, st.Prompt, st.Status,
		boolToInt(st.Background),
		timeToUnix(st.StartedAt), timeToUnix(st.FinishedAt),
		st.Result, st.Error, st.SessionID, st.WorktreePath, st.ParentID,
		st.ParentJobID, st.Depth,
		st.InputTokens, st.OutputTokens, st.MessagesJSON, st.HistoryJSON,
	)
	if err != nil {
		return fmt.Errorf("sqlite: save subtask: %w", err)
	}
	return nil
}

// LoadSubtask implements SubtaskStore.
func (s *sqliteStore) LoadSubtask(ctx context.Context, id string) (*Subtask, error) {
	if err := s.ensureSubtaskSchema(ctx); err != nil {
		return nil, err
	}
	row := s.db.QueryRowContext(ctx, `
		SELECT id, description, agent, model, prompt, status, background,
		       started_at, finished_at, result, error, session_id, worktree_path,
		       parent_id, parent_job_id, depth, input_tokens, output_tokens, messages, history
		FROM subtasks WHERE id = ?`, id)
	return scanSubtask(row.Scan)
}

// ListSubtasks implements SubtaskStore.
func (s *sqliteStore) ListSubtasks(ctx context.Context, parentID string) ([]*Subtask, error) {
	if err := s.ensureSubtaskSchema(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, description, agent, model, prompt, status, background,
		       started_at, finished_at, result, error, session_id, worktree_path,
		       parent_id, parent_job_id, depth, input_tokens, output_tokens, messages, history
		FROM subtasks
		WHERE parent_id = ? OR parent_id = ''
		ORDER BY started_at DESC`, parentID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list subtasks: %w", err)
	}
	defer func() { _ = rows.Close() }() // rows; close error is not actionable

	var out []*Subtask
	for rows.Next() {
		st, err := scanSubtask(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// ListAllSubtasks implements SubtaskStore.
func (s *sqliteStore) ListAllSubtasks(ctx context.Context) ([]*Subtask, error) {
	if err := s.ensureSubtaskSchema(ctx); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, description, agent, model, prompt, status, background,
		       started_at, finished_at, result, error, session_id, worktree_path,
		       parent_id, parent_job_id, depth, input_tokens, output_tokens, messages, history
		FROM subtasks
		ORDER BY started_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list all subtasks: %w", err)
	}
	defer func() { _ = rows.Close() }() // rows; close error is not actionable

	var out []*Subtask
	for rows.Next() {
		st, err := scanSubtask(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func scanSubtask(scan func(...any) error) (*Subtask, error) {
	var (
		st           Subtask
		startedUnix  int64
		finishedUnix int64
		bg           int
	)
	err := scan(
		&st.ID, &st.Description, &st.Agent, &st.Model, &st.Prompt, &st.Status, &bg,
		&startedUnix, &finishedUnix,
		&st.Result, &st.Error, &st.SessionID, &st.WorktreePath,
		&st.ParentID, &st.ParentJobID, &st.Depth, &st.InputTokens, &st.OutputTokens, &st.MessagesJSON,
		&st.HistoryJSON,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("sqlite: scan subtask: %w", err)
	}
	st.Background = bg != 0
	if startedUnix > 0 {
		st.StartedAt = time.Unix(startedUnix, 0)
	}
	if finishedUnix > 0 {
		st.FinishedAt = time.Unix(finishedUnix, 0)
	}
	return &st, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func timeToUnix(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

// AsSubtaskStore returns a SubtaskStore when the Store is SQLite-backed.
func AsSubtaskStore(s Store) SubtaskStore {
	if st, ok := s.(*sqliteStore); ok {
		return st
	}
	return nil
}
