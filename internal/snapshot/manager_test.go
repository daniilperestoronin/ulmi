package snapshot_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
)

type stubBackend struct {
	captures []string
	records  int
}

func (s *stubBackend) Capture(path string) (snapshot.BlobID, error) {
	s.captures = append(s.captures, path)
	return "blob-1", nil
}

func (s *stubBackend) Record(path string, op snapshot.Op, before snapshot.BlobID, msgID string) (snapshot.Entry, error) {
	s.records++
	return snapshot.Entry{ID: "e1", Op: op, Path: path, BeforeBlob: before, ToolMessageID: msgID}, nil
}

func (s *stubBackend) ReadBlob(id snapshot.BlobID) ([]byte, error) {
	if id == "" {
		return nil, nil
	}
	return []byte("content"), nil
}

func (s *stubBackend) Cursor() (snapshot.Entry, bool) { return snapshot.Entry{}, false }
func (s *stubBackend) MoveCursor(snapshot.Direction) (snapshot.Entry, bool) {
	return snapshot.Entry{}, false
}
func (s *stubBackend) Peek(snapshot.Direction) (snapshot.Entry, bool) { return snapshot.Entry{}, false }
func (s *stubBackend) History(snapshot.ListOptions) ([]snapshot.Entry, error) {
	return nil, nil
}
func (s *stubBackend) Truncate(snapshot.EntryID) error { return nil }
func (s *stubBackend) Close() error                    { return nil }

func TestManager_Capture_OutsideWorkspace(t *testing.T) {
	root := t.TempDir()
	backend := &stubBackend{}
	mgr := snapshot.New(backend, snapshot.ManagerConfig{WorkspaceRoot: root})

	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := mgr.Capture(outside)
	if !errors.Is(err, snapshot.ErrOutsideWorkspace) {
		t.Fatalf("Capture outside workspace: %v", err)
	}
	if len(backend.captures) != 0 {
		t.Fatal("backend must not be called for rejected paths")
	}
}

func TestManager_Capture_FileTooLarge(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "big.txt")
	if err := os.WriteFile(path, []byte("hello world"), 0o644); err != nil {
		t.Fatal(err)
	}
	backend := &stubBackend{}
	mgr := snapshot.New(backend, snapshot.ManagerConfig{
		WorkspaceRoot: root,
		MaxFileSize:   4,
	})
	_, err := mgr.Capture(path)
	if !errors.Is(err, snapshot.ErrFileTooLarge) {
		t.Fatalf("Capture large file: %v", err)
	}
}

func TestManager_CaptureAndRecord_Delegates(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "a.txt")
	if err := os.WriteFile(path, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	backend := &stubBackend{}
	mgr := snapshot.New(backend, snapshot.ManagerConfig{WorkspaceRoot: root})
	blob, err := mgr.Capture(path)
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	if blob != "blob-1" {
		t.Fatalf("blob = %q", blob)
	}
	entry, err := mgr.Record(path, snapshot.OpWrite, blob, "msg-1")
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if entry.Op != snapshot.OpWrite || entry.ToolMessageID != "msg-1" {
		t.Errorf("entry = %+v", entry)
	}
	if backend.records != 1 {
		t.Fatalf("records = %d", backend.records)
	}
}

func TestManager_Undo_NothingToUndo(t *testing.T) {
	mgr := snapshot.New(&stubBackend{}, snapshot.ManagerConfig{})
	_, err := mgr.Undo()
	if !errors.Is(err, snapshot.ErrNothingToUndo) {
		t.Fatalf("Undo empty: %v", err)
	}
}
