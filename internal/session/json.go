package session

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// jsonStore persists each session as an individual JSON file inside a
// directory.  Listing reads all files and sorts them by UpdatedAt.
type jsonStore struct {
	dir string
}

// openJSON creates a JSON store rooted at dir, creating the directory if
// needed.
func openJSON(ctx context.Context, dir string) (*jsonStore, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("json store: create directory %s: %w", dir, err)
	}
	return &jsonStore{dir: dir}, nil
}

func (s *jsonStore) filePath(id string) string {
	return filepath.Join(s.dir, id+".json")
}

// Save implements Store. When sess.ID is empty a new UUID is assigned.
func (s *jsonStore) Save(_ context.Context, sess *Session) error {
	if sess.ID == "" {
		sess.ID = NewID()
	}
	now := time.Now()
	if sess.CreatedAt.IsZero() {
		sess.CreatedAt = now
	}
	sess.UpdatedAt = now

	data, err := json.MarshalIndent(sess, "", "  ")
	if err != nil {
		return fmt.Errorf("json store: marshal session: %w", err)
	}
	if err := os.WriteFile(s.filePath(sess.ID), data, 0o600); err != nil {
		return fmt.Errorf("json store: write %s: %w", sess.ID, err)
	}
	return nil
}

// Load implements Store. It returns ErrNotFound when no such session exists.
func (s *jsonStore) Load(_ context.Context, id string) (*Session, error) {
	data, err := os.ReadFile(s.filePath(id))
	if os.IsNotExist(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("json store: read %s: %w", id, err)
	}
	var sess Session
	if err := json.Unmarshal(data, &sess); err != nil {
		return nil, fmt.Errorf("json store: parse %s: %w", id, err)
	}
	return &sess, nil
}

// List implements Store. Sessions are ordered by UpdatedAt descending.
func (s *jsonStore) List(_ context.Context, opts ListOptions) ([]*Session, error) {
	entries, err := os.ReadDir(s.dir)
	if os.IsNotExist(err) {
		return []*Session{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("json store: read dir: %w", err)
	}

	sessions := []*Session{}
	search := strings.ToLower(opts.Search)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.dir, entry.Name()))
		if err != nil {
			continue // skip unreadable files
		}
		var sess Session
		if err := json.Unmarshal(data, &sess); err != nil {
			continue // skip corrupt files
		}
		if search != "" && !strings.Contains(strings.ToLower(sess.Title), search) {
			continue
		}
		sessions = append(sessions, &sess)
	}

	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
	})

	if opts.Offset > 0 {
		if opts.Offset >= len(sessions) {
			return []*Session{}, nil
		}
		sessions = sessions[opts.Offset:]
	}
	if opts.Limit > 0 && opts.Limit < len(sessions) {
		sessions = sessions[:opts.Limit]
	}
	return sessions, nil
}

// Delete implements Store. It returns ErrNotFound when the session does not exist.
func (s *jsonStore) Delete(_ context.Context, id string) error {
	err := os.Remove(s.filePath(id))
	if os.IsNotExist(err) {
		return ErrNotFound
	}
	return err
}

// Close implements Store. JSON files need no teardown.
func (s *jsonStore) Close() error { return nil }
