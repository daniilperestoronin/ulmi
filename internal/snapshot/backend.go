// Package snapshot provides undo/redo file-mutation tracking for ulmi.
//
// Two pluggable backends are supported:
//   - "cas"       — internal content-addressable storage (default, no external deps)
//   - "shadowgit" — isolated git repository per session (inspired by shadowgit approach)
//
// Usage overview:
//
//	open := snapshotOpener(cfg) // composition root; see internal/cli
//	mgr, err := open(sessionID, workspaceRoot)
//	defer mgr.Close()
//
//	// In an edit tool (before mutation):
//	beforeBlob, _ := mgr.Capture(filePath)
//	// ... mutate file ...
//	_, _ = mgr.Record(filePath, snapshot.OpEdit, beforeBlob, msgID)
//
//	// In the TUI:
//	result, err := mgr.Undo()   // or mgr.Redo()
//	// result.Diff is a formatted string for renderDiff in chat.go
package snapshot

import (
	"errors"
	"time"
)

// BlobID uniquely identifies stored file content within a backend.
//
// The format is backend-specific:
//   - CAS: sha256 hex digest of the raw content
//   - shadowgit: git blob object SHA1 hex digest
//
// An empty BlobID ("") represents the absence of a file (file was deleted or
// did not yet exist before a "write" that created it).
type BlobID string

// EntryID uniquely identifies a journal entry within a backend.
//
// Format is backend-specific:
//   - CAS: zero-padded 16-hex sequential number
//   - shadowgit: git commit SHA1 hex digest of the post-mutation commit
type EntryID string

// Op is the mutation operation recorded in a journal entry.
type Op string

const (
	// OpEdit means the file was modified in place (edit tool).
	OpEdit Op = "edit"
	// OpWrite means the file was created or fully overwritten (write tool).
	OpWrite Op = "write"
	// OpDelete means the file was deleted (delete tool).
	OpDelete Op = "delete"
)

// Direction indicates which way to move the cursor in the journal.
type Direction int

const (
	// Backward moves toward older entries (undo direction).
	Backward Direction = -1
	// Forward moves toward newer entries (redo direction).
	Forward Direction = 1
)

// Entry represents a single file-mutation event in the snapshot journal.
type Entry struct {
	// ID uniquely identifies this entry within the backend.
	ID EntryID `json:"id"`
	// Seq is a monotonically increasing counter, useful for ordering.
	Seq int64 `json:"seq"`
	// Timestamp records when the mutation occurred.
	Timestamp time.Time `json:"timestamp"`
	// Op is the type of mutation.
	Op Op `json:"op"`
	// Path is the absolute filesystem path of the file that was mutated.
	Path string `json:"path"`
	// BeforeBlob is the content before the mutation. Empty = file didn't exist.
	BeforeBlob BlobID `json:"before_blob"`
	// AfterBlob is the content after the mutation. Empty = file was deleted.
	AfterBlob BlobID `json:"after_blob"`
	// ToolMessageID links the entry to the LLM message that triggered it.
	ToolMessageID string `json:"tool_message_id,omitempty"`
	// External is true when the file was modified outside ulmi between
	// the last recorded mutation and this Capture call.
	External bool `json:"external,omitempty"`
}

// ListOptions controls the History query.
type ListOptions struct {
	// Limit caps the number of entries returned (0 = no limit).
	Limit int
	// Offset skips the first N entries.
	Offset int
}

// Sentinel errors returned by Manager and Backend operations.
var (
	// ErrNothingToUndo is returned by Manager.Undo when the cursor is already at
	// the oldest entry or the journal is empty.
	ErrNothingToUndo = errors.New("snapshot: nothing to undo")

	// ErrNothingToRedo is returned by Manager.Redo when there are no entries
	// ahead of the cursor (redo stack is empty).
	ErrNothingToRedo = errors.New("snapshot: nothing to redo")

	// ErrBlobNotFound is returned when ReadBlob cannot locate the content.
	ErrBlobNotFound = errors.New("snapshot: blob not found")

	// ErrFileTooLarge is returned by Manager.Capture when the file exceeds
	// the configured MaxFileSize.
	ErrFileTooLarge = errors.New("snapshot: file too large to snapshot")

	// ErrOutsideWorkspace is returned by Manager.Capture when the path is
	// outside WorkspaceRoot and AllowOutsideWorkspace is false.
	ErrOutsideWorkspace = errors.New("snapshot: path is outside workspace")
)

// Backend is the pluggable storage contract for the snapshot system.
//
// Implementations must be safe for sequential use from a single goroutine.
// Bubble Tea's update loop serialises all calls so no locking is required at
// this level.
type Backend interface {
	// Capture reads path and stores its current content as an immutable blob.
	//
	// If path does not exist, Capture returns an empty BlobID ("") representing
	// "the file did not exist before this mutation".
	//
	// The returned BlobID must later be passed as the beforeBlob argument to Record.
	Capture(path string) (BlobID, error)

	// Record stores the current on-disk content of path as the post-mutation
	// blob, appends a journal entry, and advances the cursor to the new entry.
	//
	// beforeBlob must be the BlobID returned by a prior Capture call on path.
	// If op == OpDelete the file no longer exists; afterBlob will be stored as "".
	//
	// Returns the newly created Entry.
	Record(path string, op Op, beforeBlob BlobID, msgID string) (Entry, error)

	// ReadBlob returns the raw byte content of a stored blob.
	//
	// A BlobID of "" (empty) returns nil content without error; the caller
	// must treat nil as "the file should not exist" when restoring.
	ReadBlob(id BlobID) ([]byte, error)

	// Cursor returns the journal entry at the current cursor position.
	// Returns false when the journal is empty.
	Cursor() (Entry, bool)

	// MoveCursor shifts the cursor one step in the given direction and returns
	// the entry at the new position.  Returns false when the boundary is reached;
	// in that case the cursor does not move.
	MoveCursor(dir Direction) (Entry, bool)

	// Peek returns the adjacent entry in dir without moving the cursor.
	// Returns false when there is no adjacent entry.
	Peek(dir Direction) (Entry, bool)

	// History returns journal entries in reverse-chronological order
	// (most recent first), subject to opts.
	History(opts ListOptions) ([]Entry, error)

	// Truncate removes all entries whose Seq is strictly greater than the Seq
	// of the entry identified by afterID.  Used to discard the redo stack when
	// a new mutation is recorded after an undo.
	//
	// If afterID is empty (""), all entries are removed.
	Truncate(afterID EntryID) error

	// Close flushes any pending writes and releases backend resources.
	Close() error
}
