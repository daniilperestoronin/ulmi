package snapshot

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/daniilperestoronin/ulmi/internal/diff"
)

// ManagerConfig holds the policy settings for a Manager.
type ManagerConfig struct {
	// WorkspaceRoot is the base directory for workspace-boundary validation.
	// Paths outside this directory are rejected unless AllowOutsideWorkspace is true.
	WorkspaceRoot string
	// MaxFileSize is the maximum file size (bytes) that will be snapshotted.
	// Files larger than this are silently skipped (tools print a warning).
	// 0 means no limit.
	MaxFileSize int64
	// AllowOutsideWorkspace permits snapshotting files whose absolute path
	// is not under WorkspaceRoot.
	AllowOutsideWorkspace bool
}

// UndoResult is returned by Manager.Undo and Manager.Redo.
type UndoResult struct {
	// Entry is the journal entry that was processed.
	Entry Entry
	// Diff is a formatted diff string suitable for renderDiff in chat.go.
	// May be empty when content is binary or unchanged.
	Diff string
}

// Manager is the high-level interface for snapshot operations.
// It wraps a Backend and enforces workspace-boundary and file-size policies.
type Manager struct {
	backend Backend
	cfg     ManagerConfig
}

// New wraps backend with the given policy configuration.
//
// The backend (CAS or ShadowGit) is typically constructed by the CLI layer
// (internal/cli) which acts as the composition root and imports the concrete
// sub-packages.  This separation avoids import cycles between the snapshot
// package and its sub-packages.
func New(backend Backend, cfg ManagerConfig) *Manager {
	return &Manager{backend: backend, cfg: cfg}
}

// OpenFunc constructs a Manager for a session.
//
// sessionID namespaces storage; workspaceRoot is the capture boundary.
// The composition root (internal/cli) closes over config and selects the
// cas or shadowgit backend. A nil OpenFunc disables undo.
type OpenFunc func(sessionID, workspaceRoot string) (*Manager, error)

// Capture reads the current content of path and stores it as an immutable blob.
// It returns the BlobID to be passed later to Record.
//
// Returns ErrOutsideWorkspace if path is outside WorkspaceRoot and
// AllowOutsideWorkspace is false.
// Returns ErrFileTooLarge if the file exceeds MaxFileSize.
func (m *Manager) Capture(path string) (BlobID, error) {
	if err := m.checkBoundary(path); err != nil {
		return "", err
	}
	if err := m.checkSize(path); err != nil {
		return "", err
	}
	return m.backend.Capture(path)
}

// Record stores the post-mutation state of path, appends a journal entry, and
// advances the cursor.
//
// If a new mutation is recorded while the cursor is not at the latest entry
// (i.e. after an undo), the redo stack is truncated first.
func (m *Manager) Record(path string, op Op, beforeBlob BlobID, msgID string) (Entry, error) {
	if err := m.checkBoundary(path); err != nil {
		return Entry{}, err
	}

	// Truncate the redo stack if needed (new mutation after undo).
	if cur, ok := m.backend.Cursor(); ok {
		if _, hasNext := m.backend.Peek(Forward); hasNext {
			// There are entries after the current cursor → discard them.
			if err := m.backend.Truncate(cur.ID); err != nil {
				return Entry{}, fmt.Errorf("snapshot: truncate redo stack: %w", err)
			}
		}
	}

	return m.backend.Record(path, op, beforeBlob, msgID)
}

// Undo restores the file at the current cursor position to its pre-mutation
// state and moves the cursor backward.
//
// Returns ErrNothingToUndo when the journal is empty or cursor is at the start.
func (m *Manager) Undo() (*UndoResult, error) {
	cur, ok := m.backend.Cursor()
	if !ok {
		return nil, ErrNothingToUndo
	}

	// Read the content we're restoring TO (before the mutation).
	beforeContent, err := m.backend.ReadBlob(cur.BeforeBlob)
	if err != nil {
		return nil, fmt.Errorf("snapshot: read before-blob: %w", err)
	}

	// Read the content currently on disk (= after-blob) for diff.
	afterContent, _ := os.ReadFile(cur.Path)

	// Restore the file.
	if err := restoreFile(cur.Path, beforeContent); err != nil {
		return nil, fmt.Errorf("snapshot: restore file %s: %w", cur.Path, err)
	}

	// Move cursor backward (may reach the start; that's fine).
	m.backend.MoveCursor(Backward)

	diffText, _, _ := diff.BuildUnified(cur.Path, string(afterContent), string(beforeContent))
	return &UndoResult{Entry: cur, Diff: diffText}, nil
}

// Redo re-applies the mutation after the current cursor and moves the cursor
// forward.
//
// Returns ErrNothingToRedo when there are no entries ahead of the cursor.
func (m *Manager) Redo() (*UndoResult, error) {
	next, ok := m.backend.Peek(Forward)
	if !ok {
		return nil, ErrNothingToRedo
	}

	// Read the after-content we're restoring TO.
	afterContent, err := m.backend.ReadBlob(next.AfterBlob)
	if err != nil {
		return nil, fmt.Errorf("snapshot: read after-blob: %w", err)
	}

	// Read the before content currently on disk for diff.
	beforeContent, _ := os.ReadFile(next.Path)

	// Restore the file.
	if err := restoreFile(next.Path, afterContent); err != nil {
		return nil, fmt.Errorf("snapshot: restore file %s: %w", next.Path, err)
	}

	// Advance the cursor.
	m.backend.MoveCursor(Forward)

	diffText, _, _ := diff.BuildUnified(next.Path, string(beforeContent), string(afterContent))
	return &UndoResult{Entry: next, Diff: diffText}, nil
}

// History delegates to the backend.
func (m *Manager) History(opts ListOptions) ([]Entry, error) {
	return m.backend.History(opts)
}

// Backend returns the underlying backend for advanced CLI operations.
func (m *Manager) Backend() Backend { return m.backend }

// Close closes the underlying backend.
func (m *Manager) Close() error { return m.backend.Close() }

// ── helpers ───────────────────────────────────────────────────────────────────

// checkBoundary validates that path is within WorkspaceRoot.
func (m *Manager) checkBoundary(path string) error {
	if m.cfg.AllowOutsideWorkspace || m.cfg.WorkspaceRoot == "" {
		return nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("snapshot: resolve path %s: %w", path, err)
	}
	root, err := filepath.Abs(m.cfg.WorkspaceRoot)
	if err != nil {
		return fmt.Errorf("snapshot: resolve workspace root: %w", err)
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil || len(rel) >= 2 && rel[:2] == ".." {
		return fmt.Errorf("%w: %s", ErrOutsideWorkspace, path)
	}
	return nil
}

// checkSize validates that the file is within the MaxFileSize limit.
func (m *Manager) checkSize(path string) error {
	if m.cfg.MaxFileSize <= 0 {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		// File doesn't exist yet (e.g., before a write that creates it) — OK.
		return nil
	}
	if info.Size() > m.cfg.MaxFileSize {
		return fmt.Errorf("%w: %s (%d bytes)", ErrFileTooLarge, path, info.Size())
	}
	return nil
}

// restoreFile writes content to path.  A nil content means "delete the file".
func restoreFile(path string, content []byte) error {
	if content == nil {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o644)
}
