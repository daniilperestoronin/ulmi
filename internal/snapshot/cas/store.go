// Package cas implements the "cas" snapshot backend using a
// content-addressable object store on the local filesystem.
//
// Layout:
//
//	<root>/
//	  objects/<sha256[:2]>/<sha256[2:]>  — gzip-compressed file content
//	  journal.jsonl                       — append-only log of Entry values
//	  cursor                              — one-line file with current EntryID
package cas

import (
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
)

// Store implements snapshot.Backend using a content-addressable filesystem store.
type Store struct {
	mu   sync.Mutex
	root string

	// In-memory mirror of journal.jsonl, loaded at Open time.
	// New entries are appended here and to the file simultaneously.
	entries []snapshot.Entry

	// curIdx is the index into entries of the current cursor.
	// -1 means "no cursor" (empty journal or before any entry).
	curIdx int

	// seq is the next sequence number to assign.
	seq int64
}

// Open creates or opens the CAS store at root.
// Existing journal data is loaded into memory; corrupted lines are skipped
// with a warning to stderr.
func Open(root string) (*Store, error) {
	for _, sub := range []string{"objects"} {
		if err := os.MkdirAll(filepath.Join(root, sub), 0o755); err != nil {
			return nil, fmt.Errorf("cas: mkdir %s: %w", sub, err)
		}
	}

	s := &Store{root: root, curIdx: -1}
	if err := s.loadJournal(); err != nil {
		return nil, err
	}
	if err := s.loadCursor(); err != nil {
		return nil, err
	}
	return s, nil
}

// ── Backend interface ─────────────────────────────────────────────────────────

// Capture reads path and stores its content as a blob.
func (s *Store) Capture(path string) (snapshot.BlobID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.captureBlob(path)
}

// Record stores the post-mutation state and appends a journal entry.
func (s *Store) Record(path string, op snapshot.Op, beforeBlob snapshot.BlobID, msgID string) (snapshot.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var afterBlob snapshot.BlobID
	var err error
	if op == snapshot.OpDelete {
		afterBlob = "" // file was deleted
	} else {
		afterBlob, err = s.captureBlob(path)
		if err != nil {
			return snapshot.Entry{}, err
		}
	}

	entry := snapshot.Entry{
		ID:            s.nextID(),
		Seq:           s.seq,
		Timestamp:     time.Now().UTC(),
		Op:            op,
		Path:          path,
		BeforeBlob:    beforeBlob,
		AfterBlob:     afterBlob,
		ToolMessageID: msgID,
	}
	s.seq++

	if err := s.appendEntry(entry); err != nil {
		return snapshot.Entry{}, err
	}
	s.entries = append(s.entries, entry)
	s.curIdx = len(s.entries) - 1
	if err := s.writeCursor(entry.ID); err != nil {
		return snapshot.Entry{}, err
	}
	return entry, nil
}

// ReadBlob returns the raw content of a blob identified by blobID.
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

// MoveCursor shifts the cursor one step in the given direction.
//
// Moving backward past the first entry brings the cursor to -1 (before-start),
// which allows Peek(Forward) to recover the first entry for Redo.
// Returns false when no journal entry is at the new position (i.e. moved to -1
// or tried to move past the end).
func (s *Store) MoveCursor(dir snapshot.Direction) (snapshot.Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := s.curIdx + int(dir)
	// Allow moving to -1 (before-start) but not beyond in either direction.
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
	// Build reversed copy.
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

// Truncate removes all entries with Seq > the Seq of the entry identified by afterID.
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
		return fmt.Errorf("cas: entry %q not found for truncate", afterID)
	}

	s.entries = s.entries[:idx+1]
	if s.curIdx > idx {
		s.curIdx = idx
	}
	return s.rewriteJournal()
}

// Close is a no-op for the CAS backend (writes are synchronous).
func (s *Store) Close() error { return nil }

// ── internal helpers ──────────────────────────────────────────────────────────

// captureBlob reads path and stores its content as a blob.
// Must be called with mu held.
func (s *Store) captureBlob(path string) (snapshot.BlobID, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return "", nil // file doesn't exist → empty BlobID
	}
	if err != nil {
		return "", fmt.Errorf("cas: read %s: %w", path, err)
	}
	return s.storeBlob(data)
}

// storeBlob writes data to the objects directory and returns its BlobID.
// Deduplication is automatic: if the blob already exists, it is not overwritten.
func (s *Store) storeBlob(data []byte) (snapshot.BlobID, error) {
	sum := sha256.Sum256(data)
	hex := hex.EncodeToString(sum[:])
	dir := filepath.Join(s.root, "objects", hex[:2])
	path := filepath.Join(dir, hex[2:])

	if _, err := os.Stat(path); err == nil {
		return snapshot.BlobID(hex), nil // already stored
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("cas: mkdir %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".tmp-")
	if err != nil {
		return "", fmt.Errorf("cas: create temp: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()

	gz := gzip.NewWriter(tmp)
	if _, err := gz.Write(data); err != nil {
		_ = tmp.Close() // leftover tmp; deferred Remove
		return "", fmt.Errorf("cas: compress: %w", err)
	}
	if err := gz.Close(); err != nil {
		_ = tmp.Close() // leftover tmp; deferred Remove
		return "", fmt.Errorf("cas: compress close: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("cas: close temp: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return "", fmt.Errorf("cas: rename blob: %w", err)
	}
	return snapshot.BlobID(hex), nil
}

// readBlob decompresses and returns the blob content.
func (s *Store) readBlob(hexID string) ([]byte, error) {
	if len(hexID) < 2 {
		return nil, snapshot.ErrBlobNotFound
	}
	path := filepath.Join(s.root, "objects", hexID[:2], hexID[2:])
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, snapshot.ErrBlobNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("cas: open blob: %w", err)
	}
	defer func() { _ = f.Close() }() // read-only blob; close error is not actionable

	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("cas: decompress: %w", err)
	}
	defer func() { _ = gz.Close() }() // gzip reader; close error is not actionable

	data, err := io.ReadAll(gz)
	if err != nil {
		return nil, fmt.Errorf("cas: read blob: %w", err)
	}
	return data, nil
}

// appendEntry appends one JSON line to journal.jsonl.
func (s *Store) appendEntry(e snapshot.Entry) error {
	path := filepath.Join(s.root, "journal.jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("cas: open journal: %w", err)
	}
	line, err := json.Marshal(e)
	if err != nil {
		_ = f.Close() // no journal line written
		return fmt.Errorf("cas: marshal entry: %w", err)
	}
	if _, err := fmt.Fprintf(f, "%s\n", line); err != nil {
		_ = f.Close() // incomplete journal append
		return fmt.Errorf("cas: write journal: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("cas: close journal: %w", err)
	}
	return nil
}

// rewriteJournal rewrites journal.jsonl from the in-memory slice.
// Used after Truncate.
func (s *Store) rewriteJournal() error {
	path := filepath.Join(s.root, "journal.jsonl")
	tmp, err := os.CreateTemp(s.root, ".journal-")
	if err != nil {
		return fmt.Errorf("cas: create temp journal: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()

	w := bufio.NewWriter(tmp)
	for _, e := range s.entries {
		line, err := json.Marshal(e)
		if err != nil {
			_ = tmp.Close() // leftover tmp; deferred Remove
			return fmt.Errorf("cas: marshal journal entry: %w", err)
		}
		if _, err := fmt.Fprintf(w, "%s\n", line); err != nil {
			_ = tmp.Close() // leftover tmp; deferred Remove
			return fmt.Errorf("cas: write journal: %w", err)
		}
	}
	if err := w.Flush(); err != nil {
		_ = tmp.Close() // leftover tmp; deferred Remove
		return fmt.Errorf("cas: flush journal: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("cas: close temp journal: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("cas: rename journal: %w", err)
	}

	// Update cursor file.
	if len(s.entries) == 0 {
		return s.writeCursor("")
	}
	return s.writeCursor(s.entries[s.curIdx].ID)
}

// loadJournal reads journal.jsonl into s.entries.
// Corrupted lines are skipped with a warning.
func (s *Store) loadJournal() error {
	path := filepath.Join(s.root, "journal.jsonl")
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cas: open journal: %w", err)
	}
	defer func() { _ = f.Close() }() // read-only journal; close error is not actionable

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		var e snapshot.Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			fmt.Fprintf(os.Stderr, "cas: skipping corrupted journal line: %v\n", err)
			continue
		}
		s.entries = append(s.entries, e)
		if e.Seq >= s.seq {
			s.seq = e.Seq + 1
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("cas: scan journal: %w", err)
	}
	return nil
}

// loadCursor reads the cursor file and sets s.curIdx.
func (s *Store) loadCursor() error {
	path := filepath.Join(s.root, "cursor")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		// Default: cursor at the latest entry.
		if len(s.entries) > 0 {
			s.curIdx = len(s.entries) - 1
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("cas: read cursor: %w", err)
	}
	id := snapshot.EntryID(strings.TrimSpace(string(data)))
	if id == "" {
		s.curIdx = -1
		return nil
	}
	for i, e := range s.entries {
		if e.ID == id {
			s.curIdx = i
			return nil
		}
	}
	// Cursor references unknown entry → default to latest.
	if len(s.entries) > 0 {
		s.curIdx = len(s.entries) - 1
	}
	return nil
}

// writeCursor atomically updates the cursor file.
func (s *Store) writeCursor(id snapshot.EntryID) error {
	path := filepath.Join(s.root, "cursor")
	tmp, err := os.CreateTemp(s.root, ".cursor-")
	if err != nil {
		return fmt.Errorf("cas: create temp cursor: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()

	if _, err := fmt.Fprintf(tmp, "%s\n", id); err != nil {
		_ = tmp.Close() // leftover tmp; deferred Remove
		return fmt.Errorf("cas: write cursor: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("cas: close cursor temp: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("cas: rename cursor: %w", err)
	}
	return nil
}

// nextID returns a new unique EntryID based on the current seq counter.
func (s *Store) nextID() snapshot.EntryID {
	return snapshot.EntryID(fmt.Sprintf("%016x", s.seq))
}
