package cli_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/cli"
	"github.com/daniilperestoronin/ulmi/internal/config"
)

func TestSnapshotOpener_OpensCAS(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	open := cli.SnapshotOpenerForTest(config.SnapshotsConfig{Path: root, Backend: "cas"})
	mgr, err := open("sess-1", root)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = mgr.Close() })
	if mgr == nil {
		t.Fatal("want manager, got nil")
	}
}

func TestSnapshotOpener_MkdirError(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	open := cli.SnapshotOpenerForTest(config.SnapshotsConfig{Path: file})
	mgr, err := open("sess-1", t.TempDir())
	if err == nil {
		if mgr != nil {
			_ = mgr.Close()
		}
		t.Fatal("want mkdir error")
	}
	if mgr != nil {
		t.Fatal("failed open must not return a manager")
	}
}

func TestSnapshotOpener_EachCallIndependent(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	open := cli.SnapshotOpenerForTest(config.SnapshotsConfig{Path: root})
	a, err := open("a", root)
	if err != nil {
		t.Fatalf("open a: %v", err)
	}
	b, err := open("b", root)
	if err != nil {
		t.Fatalf("open b: %v", err)
	}
	t.Cleanup(func() {
		_ = a.Close()
		_ = b.Close()
	})
	if a == b {
		t.Fatal("opener must not share a manager across sessions")
	}
}
