package cas_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/snapshot/cas"
)

func openStore(t *testing.T) *cas.Store {
	t.Helper()
	root := t.TempDir()
	s, err := cas.Open(root)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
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

// TestCaptureAndRecord verifies basic capture+record round-trip.
func TestCaptureAndRecord(t *testing.T) {
	s := openStore(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "hello.txt")

	writeFile(t, file, "before")
	before, err := s.Capture(file)
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}

	writeFile(t, file, "after")
	entry, err := s.Record(file, snapshot.OpEdit, before, "msg1")
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if entry.Op != snapshot.OpEdit {
		t.Errorf("op = %q, want %q", entry.Op, snapshot.OpEdit)
	}
	if entry.BeforeBlob != before {
		t.Error("BeforeBlob mismatch")
	}

	// Verify blobs can be read back.
	bc, err := s.ReadBlob(entry.BeforeBlob)
	if err != nil {
		t.Fatalf("ReadBlob before: %v", err)
	}
	if string(bc) != "before" {
		t.Errorf("before content = %q, want %q", bc, "before")
	}

	ac, err := s.ReadBlob(entry.AfterBlob)
	if err != nil {
		t.Fatalf("ReadBlob after: %v", err)
	}
	if string(ac) != "after" {
		t.Errorf("after content = %q, want %q", ac, "after")
	}
}

// TestDeduplication verifies identical content maps to the same BlobID.
func TestDeduplication(t *testing.T) {
	s := openStore(t)
	dir := t.TempDir()
	f1 := filepath.Join(dir, "a.txt")
	f2 := filepath.Join(dir, "b.txt")
	writeFile(t, f1, "same")
	writeFile(t, f2, "same")

	id1, _ := s.Capture(f1)
	id2, _ := s.Capture(f2)
	if id1 != id2 {
		t.Errorf("identical content: blob ids differ: %q vs %q", id1, id2)
	}
}

// TestCaptureMissingFile returns empty BlobID for non-existent files.
func TestCaptureMissingFile(t *testing.T) {
	s := openStore(t)
	id, err := s.Capture("/nonexistent/path/file.txt")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "" {
		t.Errorf("want empty BlobID for missing file, got %q", id)
	}
}

// TestUndoRedo verifies cursor navigation and file restoration via Undo/Redo.
func TestUndoRedo(t *testing.T) {
	s := openStore(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")
	workspaceRoot := dir

	mgr := snapshot.New(s, snapshot.ManagerConfig{
		WorkspaceRoot: workspaceRoot,
		MaxFileSize:   1 << 20,
	})

	writeFile(t, file, "v1")
	before, _ := mgr.Capture(file)
	writeFile(t, file, "v2")
	if _, err := mgr.Record(file, snapshot.OpEdit, before, ""); err != nil {
		t.Fatalf("Record: %v", err)
	}

	// Undo → file should be restored to v1.
	res, err := mgr.Undo()
	if err != nil {
		t.Fatalf("Undo: %v", err)
	}
	if res == nil {
		t.Fatal("expected non-nil result")
	}
	content, _ := os.ReadFile(file)
	if string(content) != "v1" {
		t.Errorf("after undo: file = %q, want %q", content, "v1")
	}

	// Redo → file should be restored to v2.
	_, err = mgr.Redo()
	if err != nil {
		t.Fatalf("Redo: %v", err)
	}
	content, _ = os.ReadFile(file)
	if string(content) != "v2" {
		t.Errorf("after redo: file = %q, want %q", content, "v2")
	}
}

// TestTruncateRedoStack verifies that a new edit after undo discards redo entries.
func TestTruncateRedoStack(t *testing.T) {
	s := openStore(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")

	mgr := snapshot.New(s, snapshot.ManagerConfig{
		WorkspaceRoot: dir,
		MaxFileSize:   1 << 20,
	})

	writeFile(t, file, "v1")
	b1, _ := mgr.Capture(file)
	writeFile(t, file, "v2")
	if _, err := mgr.Record(file, snapshot.OpEdit, b1, ""); err != nil {
		t.Fatal(err)
	}

	// Undo so redo stack is non-empty.
	if _, err := mgr.Undo(); err != nil {
		t.Fatal(err)
	}

	// New edit should truncate redo stack.
	b2, _ := mgr.Capture(file)
	writeFile(t, file, "v3")
	if _, err := mgr.Record(file, snapshot.OpEdit, b2, ""); err != nil {
		t.Fatal(err)
	}

	// Redo should fail now.
	if _, err := mgr.Redo(); err == nil {
		t.Error("expected redo to fail after truncation")
	}
}

// TestDeleteUndoRestores verifies that undoing a delete re-creates the file.
func TestDeleteUndoRestores(t *testing.T) {
	s := openStore(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "f.txt")

	mgr := snapshot.New(s, snapshot.ManagerConfig{
		WorkspaceRoot: dir,
		MaxFileSize:   1 << 20,
	})

	writeFile(t, file, "content")
	before, _ := mgr.Capture(file)
	_ = os.Remove(file)
	if _, err := mgr.Record(file, snapshot.OpDelete, before, ""); err != nil {
		t.Fatal(err)
	}

	if _, err := mgr.Undo(); err != nil {
		t.Fatalf("Undo delete: %v", err)
	}

	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("ReadFile after undo: %v", err)
	}
	if string(got) != "content" {
		t.Errorf("restored content = %q, want %q", got, "content")
	}
}

// TestNothingToUndo verifies ErrNothingToUndo on empty store.
func TestNothingToUndo(t *testing.T) {
	s := openStore(t)
	mgr := snapshot.New(s, snapshot.ManagerConfig{})
	_, err := mgr.Undo()
	if !errors.Is(err, snapshot.ErrNothingToUndo) {
		t.Errorf("want ErrNothingToUndo, got %v", err)
	}
}

// TestJournalPersistence verifies that re-opening the store replays the journal.
func TestJournalPersistence(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "store")
	workspace := dir

	// First session.
	s1, _ := cas.Open(root)
	file := filepath.Join(workspace, "p.txt")
	writeFile(t, file, "hello")
	before, _ := s1.Capture(file)
	writeFile(t, file, "world")
	_, _ = s1.Record(file, snapshot.OpEdit, before, "")
	_ = s1.Close()

	// Second session — should see the entry from first.
	s2, err := cas.Open(root)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	cur, ok := s2.Cursor()
	if !ok {
		t.Fatal("cursor not found after reopen")
	}
	if cur.Op != snapshot.OpEdit {
		t.Errorf("op = %q, want %q", cur.Op, snapshot.OpEdit)
	}
}

// TestCorruptedJournalLine verifies graceful recovery on a bad JSON line.
func TestCorruptedJournalLine(t *testing.T) {
	root := t.TempDir()

	// Write a valid entry followed by a corrupt line.
	jPath := filepath.Join(root, "journal.jsonl")
	if err := os.WriteFile(jPath,
		[]byte(`{"id":"0000000000000000","seq":0,"timestamp":"2024-01-01T00:00:00Z","op":"edit","path":"/x","before_blob":"","after_blob":""}
NOT_VALID_JSON
`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Should open without error; corrupt line is skipped.
	s, err := cas.Open(root)
	if err != nil {
		t.Fatalf("Open with corrupted journal: %v", err)
	}
	defer func() { _ = s.Close() }()

	_, ok := s.Cursor()
	if !ok {
		t.Error("expected cursor at valid entry")
	}
}
