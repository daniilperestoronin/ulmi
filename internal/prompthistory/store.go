// Package prompthistory persists composer prompt recall (↑/↓ / Ctrl+R).
//
// Unlike session.Store (LLM transcripts), this store holds raw user input
// lines tagged with cwd and optional session id. The default backend is
// SQLite under ~/.local/share/ulmi/; the Store interface allows other
// backends later.
package prompthistory

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

// Entry is one submitted composer prompt.
type Entry struct {
	ID        string
	Text      string
	CWD       string
	SessionID string
	CreatedAt time.Time
}

// ListOptions controls List queries.
type ListOptions struct {
	CWD    string // empty = all projects
	Query  string // case-insensitive substring filter on text
	Limit  int    // 0 = unlimited
	Offset int
}

// Store persists prompt history entries.
// Implementations must be safe for use from a single goroutine.
type Store interface {
	// Append inserts an entry. Empty text is ignored. Consecutive duplicates
	// for the same CWD are skipped. When e.ID is empty a new ID is assigned.
	Append(ctx context.Context, e *Entry) error

	// List returns entries newest-first.
	List(ctx context.Context, opts ListOptions) ([]Entry, error)

	// Trim deletes oldest entries until at most maxEntries remain.
	// maxEntries <= 0 is a no-op.
	Trim(ctx context.Context, maxEntries int) error

	Close() error
}

// OpenContext opens (and creates if necessary) a prompt-history store.
//
// Backend is selected from cfg.Storage:
//   - "sqlite" or "" → SQLite (default)
//
// When cfg.Path is empty the default path under ~/.local/share/ulmi/ is used.
// SQLite migrations honor ctx so callers can cancel create/migrate on SIGINT.
func OpenContext(ctx context.Context, cfg config.PromptHistoryConfig) (Store, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !cfg.IsEnabled() {
		return nopStore{}, nil
	}
	path := expandHome(cfg.Path)
	if path == "" {
		var err error
		path, err = defaultPath()
		if err != nil {
			return nil, fmt.Errorf("prompt history: resolve default path: %w", err)
		}
	}
	switch cfg.Storage {
	case "", "sqlite":
		return openSQLite(ctx, path)
	default:
		return nil, fmt.Errorf("prompt history: unknown storage %q", cfg.Storage)
	}
}

func defaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	base := filepath.Join(home, ".local", "share", "ulmi")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(base, "prompt-history.db"), nil
}

func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return filepath.Join(home, path[2:])
	}
	return path
}

// nopStore is used when prompt history is disabled.
type nopStore struct{}

// Append implements Store.
func (nopStore) Append(context.Context, *Entry) error { return nil }

// List implements Store.
func (nopStore) List(context.Context, ListOptions) ([]Entry, error) {
	return nil, nil
}

// Trim implements Store.
func (nopStore) Trim(context.Context, int) error { return nil }

// Close implements Store.
func (nopStore) Close() error { return nil }
