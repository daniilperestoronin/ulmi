// Package cli is the composition root: Cobra commands, TUI launch, and
// wiring of snapshot backends. snapshotfactory.go imports both concrete
// backends (cas, shadowgit) here to avoid import cycles in internal/snapshot.
package cli

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/snapshot/cas"
	"github.com/daniilperestoronin/ulmi/internal/snapshot/shadowgit"
)

const (
	defaultSnapshotMaxFileSize = 10 << 20
	snapshotDirPerm            = 0o755
)

// snapshotOpener returns an OpenFunc that closes over cfg. The TUI stores the
// func on Deps and rebinds when the session id changes. Headless snapshot
// commands call it once. Errors are returned, not logged-and-nil.
func snapshotOpener(cfg config.SnapshotsConfig) snapshot.OpenFunc {
	return func(sessionID, workspaceRoot string) (*snapshot.Manager, error) {
		return openSnapshotStore(cfg, sessionID, workspaceRoot)
	}
}

func openSnapshotStore(cfg config.SnapshotsConfig, sessionID, workspaceRoot string) (*snapshot.Manager, error) {
	root := cfg.Path
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("resolve home dir: %w", err)
		}
		root = filepath.Join(home, ".cache", "ulmi", "snapshots")
	}

	sessionRoot := filepath.Join(root, sessionID)
	if err := os.MkdirAll(sessionRoot, snapshotDirPerm); err != nil {
		return nil, fmt.Errorf("mkdir %s: %w", sessionRoot, err)
	}

	var b snapshot.Backend
	var err error
	backendName := cfg.Backend
	switch backendName {
	case "shadowgit":
		b, err = shadowgit.Open(sessionRoot, workspaceRoot)
	default:
		backendName = "cas"
		b, err = cas.Open(sessionRoot)
	}
	if err != nil {
		return nil, fmt.Errorf("open %s backend: %w", backendName, err)
	}

	maxSize := cfg.MaxFileSize
	if maxSize == 0 {
		maxSize = defaultSnapshotMaxFileSize
	}

	return snapshot.New(b, snapshot.ManagerConfig{
		WorkspaceRoot:         workspaceRoot,
		MaxFileSize:           maxSize,
		AllowOutsideWorkspace: cfg.AllowOutsideWorkspace,
	}), nil
}
