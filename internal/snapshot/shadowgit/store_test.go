package shadowgit_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/snapshot/shadowgit"
)

func openStore(t *testing.T) (*shadowgit.Store, string) {
	t.Helper()
	root := t.TempDir()
	workspace := t.TempDir()
	s, err := shadowgit.Open(root, workspace)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s, workspace
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestBasicCaptureRecord verifies capture+record produces a readable blob.
func TestBasicCaptureRecord(t *testing.T) {
	s, workspace := openStore(t)
	file := filepath.Join(workspace, "hello.txt")

	writeFile(t, file, "before")
	before, err := s.Capture(file)
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	if before == "" {
		t.Error("expected non-empty BlobID for existing file")
	}

	writeFile(t, file, "after")
	entry, err := s.Record(file, snapshot.OpEdit, before, "msg1")
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if entry.BeforeBlob != before {
		t.Error("BeforeBlob mismatch")
	}
	if entry.AfterBlob == "" {
		t.Error("expected non-empty AfterBlob")
	}

	// Read back both blobs.
	bc, err := s.ReadBlob(entry.BeforeBlob)
	if err != nil {
		t.Fatalf("ReadBlob before: %v", err)
	}
	if string(bc) != "before" {
		t.Errorf("before = %q, want \"before\"", bc)
	}

	ac, err := s.ReadBlob(entry.AfterBlob)
	if err != nil {
		t.Fatalf("ReadBlob after: %v", err)
	}
	if string(ac) != "after" {
		t.Errorf("after = %q, want \"after\"", ac)
	}
}

// TestCaptureMissingFile returns empty BlobID for a non-existent file.
func TestCaptureMissingFile(t *testing.T) {
	s, workspace := openStore(t)
	id, err := s.Capture(filepath.Join(workspace, "nope.txt"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "" {
		t.Errorf("want empty BlobID, got %q", id)
	}
}

// TestIdempotentOpen verifies that opening an existing shadow repo succeeds.
func TestIdempotentOpen(t *testing.T) {
	root := t.TempDir()
	workspace := t.TempDir()

	s1, err := shadowgit.Open(root, workspace)
	if err != nil {
		t.Fatalf("first Open: %v", err)
	}
	file := filepath.Join(workspace, "f.txt")
	writeFile(t, file, "v1")
	before, _ := s1.Capture(file)
	writeFile(t, file, "v2")
	_, _ = s1.Record(file, snapshot.OpEdit, before, "")
	_ = s1.Close()

	s2, err := shadowgit.Open(root, workspace)
	if err != nil {
		t.Fatalf("second Open: %v", err)
	}
	defer func() { _ = s2.Close() }()

	_, ok := s2.Cursor()
	if !ok {
		t.Error("cursor not found after re-opening shadow repo")
	}
}

// TestUndoRedo verifies undo and redo restore file contents correctly.
func TestUndoRedo(t *testing.T) {
	s, workspace := openStore(t)
	file := filepath.Join(workspace, "f.txt")

	mgr := snapshot.New(s, snapshot.ManagerConfig{
		WorkspaceRoot: workspace,
		MaxFileSize:   1 << 20,
	})

	writeFile(t, file, "v1")
	before, _ := mgr.Capture(file)
	writeFile(t, file, "v2")
	if _, err := mgr.Record(file, snapshot.OpEdit, before, ""); err != nil {
		t.Fatalf("Record: %v", err)
	}

	if _, err := mgr.Undo(); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	content, _ := os.ReadFile(file)
	if string(content) != "v1" {
		t.Errorf("after undo: %q, want \"v1\"", content)
	}

	if _, err := mgr.Redo(); err != nil {
		t.Fatalf("Redo: %v", err)
	}
	content, _ = os.ReadFile(file)
	if string(content) != "v2" {
		t.Errorf("after redo: %q, want \"v2\"", content)
	}
}

// TestDeleteUndoRestores verifies undo re-creates a deleted file.
func TestDeleteUndoRestores(t *testing.T) {
	s, workspace := openStore(t)
	file := filepath.Join(workspace, "f.txt")

	mgr := snapshot.New(s, snapshot.ManagerConfig{
		WorkspaceRoot: workspace,
		MaxFileSize:   1 << 20,
	})

	writeFile(t, file, "data")
	before, _ := mgr.Capture(file)
	_ = os.Remove(file)
	if _, err := mgr.Record(file, snapshot.OpDelete, before, ""); err != nil {
		t.Fatalf("Record delete: %v", err)
	}

	if _, err := mgr.Undo(); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("ReadFile after undo: %v", err)
	}
	if string(got) != "data" {
		t.Errorf("restored = %q, want \"data\"", got)
	}
}

// TestNothingToUndo verifies ErrNothingToUndo on empty store.
func TestNothingToUndo(t *testing.T) {
	s, _ := openStore(t)
	mgr := snapshot.New(s, snapshot.ManagerConfig{})
	_, err := mgr.Undo()
	if !errors.Is(err, snapshot.ErrNothingToUndo) {
		t.Errorf("want ErrNothingToUndo, got %v", err)
	}
}
