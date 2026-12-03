package session

import (
	"context"
	"time"
)

// Subtask is a persisted sub-agent job record.
type Subtask struct {
	ID           string    `json:"id"`
	Description  string    `json:"description"`
	Agent        string    `json:"agent"`
	Model        string    `json:"model"`
	Prompt       string    `json:"prompt"`
	Status       string    `json:"status"`
	Background   bool      `json:"background"`
	StartedAt    time.Time `json:"started_at"`
	FinishedAt   time.Time `json:"finished_at"`
	Result       string    `json:"result"`
	Error        string    `json:"error"`
	SessionID    string    `json:"session_id"`
	WorktreePath string    `json:"worktree_path"`
	ParentID     string    `json:"parent_id"`
	ParentJobID  string    `json:"parent_job_id,omitempty"`
	Depth        int       `json:"depth,omitempty"`
	InputTokens  int       `json:"input_tokens"`
	OutputTokens int       `json:"output_tokens"`
	MessagesJSON string    `json:"messages_json,omitempty"`
	HistoryJSON  string    `json:"history_json,omitempty"` // full LLM message history for resume
}

// SubtaskStore persists sub-agent job records.
type SubtaskStore interface {
	// SaveSubtask creates or updates a sub-agent job record.
	SaveSubtask(ctx context.Context, st *Subtask) error
	// LoadSubtask retrieves a subtask by ID.
	// Returns ErrNotFound when no such subtask exists.
	LoadSubtask(ctx context.Context, id string) (*Subtask, error)
	// ListSubtasks returns subtasks for parentID, newest first.
	ListSubtasks(ctx context.Context, parentID string) ([]*Subtask, error)
	// ListAllSubtasks returns subtasks across all parent sessions (newest first).
	ListAllSubtasks(ctx context.Context) ([]*Subtask, error)
}
