package shadowgit

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
)

func (s *Store) loadJournal() error {
	path := filepath.Join(s.root, "journal.jsonl")
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("shadowgit: open journal: %w", err)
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
			fmt.Fprintf(os.Stderr, "shadowgit: skipping corrupted journal line: %v\n", err)
			continue
		}
		s.entries = append(s.entries, e)
		if e.Seq >= s.seq {
			s.seq = e.Seq + 1
		}
	}
	return sc.Err()
}

func (s *Store) loadCursor() error {
	path := filepath.Join(s.root, "cursor")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		if len(s.entries) > 0 {
			s.curIdx = len(s.entries) - 1
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("shadowgit: read cursor: %w", err)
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
	if len(s.entries) > 0 {
		s.curIdx = len(s.entries) - 1
	}
	return nil
}

func (s *Store) writeCursor(id snapshot.EntryID) error {
	path := filepath.Join(s.root, "cursor")
	tmp, err := os.CreateTemp(s.root, ".cursor-")
	if err != nil {
		return fmt.Errorf("shadowgit: create temp cursor: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := fmt.Fprintf(tmp, "%s\n", id); err != nil {
		_ = tmp.Close() // leftover tmp; deferred Remove
		return fmt.Errorf("shadowgit: write cursor: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("shadowgit: close cursor temp: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("shadowgit: rename cursor: %w", err)
	}
	return nil
}

func (s *Store) appendEntry(e snapshot.Entry) error {
	path := filepath.Join(s.root, "journal.jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("shadowgit: open journal: %w", err)
	}
	line, err := json.Marshal(e)
	if err != nil {
		_ = f.Close() // no journal line written
		return fmt.Errorf("shadowgit: marshal entry: %w", err)
	}
	if _, err := fmt.Fprintf(f, "%s\n", line); err != nil {
		_ = f.Close() // incomplete journal append
		return fmt.Errorf("shadowgit: write journal: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("shadowgit: close journal: %w", err)
	}
	return nil
}

func (s *Store) rewriteJournal() error {
	path := filepath.Join(s.root, "journal.jsonl")
	tmp, err := os.CreateTemp(s.root, ".journal-")
	if err != nil {
		return fmt.Errorf("shadowgit: create temp journal: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()

	w := bufio.NewWriter(tmp)
	for _, e := range s.entries {
		line, err := json.Marshal(e)
		if err != nil {
			_ = tmp.Close() // leftover tmp; deferred Remove
			return fmt.Errorf("shadowgit: marshal journal entry: %w", err)
		}
		if _, err := fmt.Fprintf(w, "%s\n", line); err != nil {
			_ = tmp.Close() // leftover tmp; deferred Remove
			return fmt.Errorf("shadowgit: write journal: %w", err)
		}
	}
	if err := w.Flush(); err != nil {
		_ = tmp.Close() // leftover tmp; deferred Remove
		return fmt.Errorf("shadowgit: flush journal: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("shadowgit: close temp journal: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("shadowgit: rename journal: %w", err)
	}
	if len(s.entries) == 0 {
		return s.writeCursor("")
	}
	return s.writeCursor(s.entries[s.curIdx].ID)
}
