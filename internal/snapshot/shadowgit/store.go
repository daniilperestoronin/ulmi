// Package shadowgit implements the "shadowgit" snapshot backend using an
// isolated git repository per session.
//
// The shadow repository is completely separate from any user git repository;
// it never modifies the user's .git directory.  Each file mutation is
// recorded as a git commit in the shadow repo, with the git blob object SHA1
// used as the BlobID.  This gives free content-deduplication via pack files.
//
// Layout:
//
//	<root>/
//	  repo/          — git work-tree managed by go-git
//	    .git/        — git internals (refs, objects, …)
//	    <mirrored files from workspace>
//	  journal.jsonl  — append-only log of snapshot.Entry values
//	  cursor         — one-line file with the current EntryID (commit SHA1)
package shadowgit

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	git "github.com/go-git/go-git/v5"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
)

const (
	gitAuthorName  = "ulmi"
	gitAuthorEmail = "snapshot@ulmi.local"
)

// Store implements snapshot.Backend using an isolated git repository.
type Store struct {
	mu            sync.Mutex
	root          string // <root>/ — parent of repo/ and journal.jsonl
	repoPath      string // <root>/repo/
	workspaceRoot string
	repo          *git.Repository
	wt            *git.Worktree

	// In-memory mirror of journal.jsonl.
	entries []snapshot.Entry
	curIdx  int
	seq     int64
}

// Open creates or opens a shadowgit store at root.
// workspaceRoot is used to compute relative paths for the git tree.
func Open(root, workspaceRoot string) (*Store, error) {
	repoPath := filepath.Join(root, "repo")
	if err := os.MkdirAll(repoPath, 0o755); err != nil {
		return nil, fmt.Errorf("shadowgit: mkdir repo: %w", err)
	}

	repo, wt, err := openOrInitRepo(repoPath)
	if err != nil {
		return nil, fmt.Errorf("shadowgit: open repo: %w", err)
	}

	s := &Store{
		root:          root,
		repoPath:      repoPath,
		workspaceRoot: workspaceRoot,
		repo:          repo,
		wt:            wt,
		curIdx:        -1,
	}
	if err := s.loadJournal(); err != nil {
		return nil, err
	}
	if err := s.loadCursor(); err != nil {
		return nil, err
	}
	return s, nil
}

// ── Backend interface ─────────────────────────────────────────────────────────

// Capture reads path, copies it into the shadow work-tree, commits it, and
// returns the git blob SHA1 as BlobID.
func (s *Store) Capture(path string) (snapshot.BlobID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.captureBlob(path, "capture")
}

// Record stores the post-mutation state as a git commit and appends to the journal.
func (s *Store) Record(path string, op snapshot.Op, beforeBlob snapshot.BlobID, msgID string) (snapshot.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var afterBlob snapshot.BlobID
	var err error

	if op == snapshot.OpDelete {
		// Remove the file from the shadow work-tree and commit.
		if err = s.deleteFromRepo(path); err != nil {
			return snapshot.Entry{}, err
		}
		afterBlob = ""
	} else {
		afterBlob, err = s.captureBlob(path, "record")
	}
	if err != nil {
		return snapshot.Entry{}, err
	}

	entry := snapshot.Entry{
		ID:            snapshot.EntryID(string(afterBlob)),
		Seq:           s.seq,
		Timestamp:     time.Now().UTC(),
		Op:            op,
		Path:          path,
		BeforeBlob:    beforeBlob,
		AfterBlob:     afterBlob,
		ToolMessageID: msgID,
	}
	// For new files (beforeBlob == ""), use a synthetic ID.
	if entry.ID == "" {
		entry.ID = snapshot.EntryID(fmt.Sprintf("del-%016x", s.seq))
	}
	s.seq++

	if err := s.appendEntry(entry); err != nil {
		return snapshot.Entry{}, err
	}
	s.entries = append(s.entries, entry)
	s.curIdx = len(s.entries) - 1
	_ = s.writeCursor(entry.ID)
	return entry, nil
}

// ReadBlob returns the raw content of a blob by its git object SHA1.
func (s *Store) ReadBlob(id snapshot.BlobID) ([]byte, error) {
	if id == "" {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readBlob(string(id))
}

// Cursor returns the entry at the current cursor position.
func (s *Store) Cursor() (snapshot.Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.curIdx < 0 || s.curIdx >= len(s.entries) {
		return snapshot.Entry{}, false
	}
	return s.entries[s.curIdx], true
}

// MoveCursor shifts the cursor one step in dir.
//
// Moving backward past the first entry brings the cursor to -1 (before-start),
// which allows Peek(Forward) to recover the first entry for Redo.
// Returns false when no journal entry is at the new position.
func (s *Store) MoveCursor(dir snapshot.Direction) (snapshot.Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.curIdx + int(dir)
	if next < -1 || next >= len(s.entries) {
		return snapshot.Entry{}, false
	}
	s.curIdx = next
	if s.curIdx < 0 {
		_ = s.writeCursor("")
		return snapshot.Entry{}, false
	}
	e := s.entries[s.curIdx]
	_ = s.writeCursor(e.ID)
	return e, true
}

// Peek returns the adjacent entry without moving the cursor.
func (s *Store) Peek(dir snapshot.Direction) (snapshot.Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.curIdx + int(dir)
	if next < 0 || next >= len(s.entries) {
		return snapshot.Entry{}, false
	}
	return s.entries[next], true
}

// History returns entries in reverse-chronological order.
func (s *Store) History(opts snapshot.ListOptions) ([]snapshot.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	n := len(s.entries)
	rev := make([]snapshot.Entry, n)
	for i, e := range s.entries {
		rev[n-1-i] = e
	}
	if opts.Offset >= len(rev) {
		return nil, nil
	}
	rev = rev[opts.Offset:]
	if opts.Limit > 0 && opts.Limit < len(rev) {
		rev = rev[:opts.Limit]
	}
	return rev, nil
}

// Truncate removes all entries after afterID.
func (s *Store) Truncate(afterID snapshot.EntryID) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if afterID == "" {
		s.entries = s.entries[:0]
		s.curIdx = -1
		s.seq = 0
		return s.rewriteJournal()
	}

	idx := -1
	for i, e := range s.entries {
		if e.ID == afterID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("shadowgit: entry %q not found for truncate", afterID)
	}
	s.entries = s.entries[:idx+1]
	if s.curIdx > idx {
		s.curIdx = idx
	}
	return s.rewriteJournal()
}

// Close is a no-op (go-git does not require explicit closing).
func (s *Store) Close() error { return nil }
