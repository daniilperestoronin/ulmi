package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

// ErrNotFound is returned when a requested session does not exist in the store.
var ErrNotFound = errors.New("session not found")

// ListOptions controls the List query.
type ListOptions struct {
	Limit  int    // maximum results (0 = unlimited)
	Offset int    // skip this many results
	Search string // case-insensitive substring filter on title
}

// Store is the persistence contract for sessions.
// Implementations must be safe for use from a single goroutine.
type Store interface {
	// Save creates or updates a session.
	// When s.ID is empty a new UUID is assigned to it.
	Save(ctx context.Context, s *Session) error

	// Load retrieves a session by ID.
	// Returns ErrNotFound when no such session exists.
	Load(ctx context.Context, id string) (*Session, error)

	// List returns sessions ordered by UpdatedAt descending.
	List(ctx context.Context, opts ListOptions) ([]*Session, error)

	// Delete removes a session by ID.
	// Returns ErrNotFound when the session does not exist.
	Delete(ctx context.Context, id string) error

	// Close releases any underlying resources (DB connections, file handles).
	Close() error
}

// OpenContext opens (and creates if necessary) a session store using the
// provided configuration. SQLite migrations honor ctx so callers (CLI, TUI
// bootstrap) can cancel create/migrate on SIGINT.
func OpenContext(ctx context.Context, cfg config.SessionsConfig) (Store, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path := expandHome(cfg.Path)
	if path == "" {
		var err error
		path, err = defaultPath(cfg.Storage)
		if err != nil {
			return nil, fmt.Errorf("session store: resolve default path: %w", err)
		}
	}

	switch cfg.Storage {
	case "json":
		return openJSON(ctx, path)
	default: // "sqlite" or ""
		return openSQLite(ctx, path)
	}
}

// expandHome replaces a leading tilde and path separator with the current user's home directory.
func expandHome(path string) string {
	if len(path) > 1 && path[0] == '~' && os.IsPathSeparator(path[1]) {
		home, err := os.UserHomeDir()
		if err != nil {
			return path
		}
		return filepath.Join(home, path[2:])
	}
	return path
}

// defaultPath returns the platform-appropriate storage path for a given
// backend type.  The parent directory is created if it does not exist.
func defaultPath(storage string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	base := filepath.Join(home, ".local", "share", "ulmi")
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	if storage == "json" {
		return filepath.Join(base, "sessions"), nil
	}
	return filepath.Join(base, "sessions.db"), nil
}
