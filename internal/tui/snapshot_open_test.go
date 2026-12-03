package tui

import (
	"errors"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	tuistatus "github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

type snapshotStubBackend struct{}

func (snapshotStubBackend) Capture(string) (snapshot.BlobID, error) { return "", nil }
func (snapshotStubBackend) Record(string, snapshot.Op, snapshot.BlobID, string) (snapshot.Entry, error) {
	return snapshot.Entry{}, nil
}
func (snapshotStubBackend) ReadBlob(snapshot.BlobID) ([]byte, error) { return nil, nil }
func (snapshotStubBackend) Cursor() (snapshot.Entry, bool)           { return snapshot.Entry{}, false }
func (snapshotStubBackend) MoveCursor(snapshot.Direction) (snapshot.Entry, bool) {
	return snapshot.Entry{}, false
}
func (snapshotStubBackend) Peek(snapshot.Direction) (snapshot.Entry, bool) {
	return snapshot.Entry{}, false
}
func (snapshotStubBackend) History(snapshot.ListOptions) ([]snapshot.Entry, error) {
	return nil, nil
}
func (snapshotStubBackend) Truncate(snapshot.EntryID) error { return nil }
func (snapshotStubBackend) Close() error                    { return nil }

func stubSnapshotMgr() *snapshot.Manager {
	return snapshot.New(snapshotStubBackend{}, snapshot.ManagerConfig{})
}

func TestEnsureSnapshotManager_NilOpenerDisablesUndo(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.sess.ID = "sess-1"
	app = ensureSnapshotManager(app)
	if app.deps.snapshotMgr != nil {
		t.Fatal("nil opener must leave snapshotMgr nil")
	}
	if app.chrome.Toast.Alive() {
		t.Fatal("nil opener must not toast")
	}
}

func TestEnsureSnapshotManager_OpenerErrorToasts(t *testing.T) {
	openErr := errors.New("disk full")
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil,
		WithSnapshotOpen(func(string, string) (*snapshot.Manager, error) {
			return nil, openErr
		}),
	)
	app.sess.ID = "sess-1"
	app = ensureSnapshotManager(app)
	if app.deps.snapshotMgr != nil {
		t.Fatal("opener error must leave manager nil")
	}
	if app.deps.snapshotSID != "sess-1" {
		t.Fatalf("snapshotSID = %q, want sess-1 so we do not retry", app.deps.snapshotSID)
	}
	if !app.chrome.Toast.Alive() {
		t.Fatal("opener error must toast")
	}
	app.chrome.Toast = tuistatus.ToastModel{}
	app = ensureSnapshotManager(app)
	if app.chrome.Toast.Alive() {
		t.Fatal("same session must not re-toast")
	}
}

func TestEnsureSnapshotManager_SessionSwitchRebinds(t *testing.T) {
	var got []string
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil,
		WithSnapshotOpen(func(sid, _ string) (*snapshot.Manager, error) {
			got = append(got, sid)
			return stubSnapshotMgr(), nil
		}),
	)
	app.status.Dir = t.TempDir()
	app.sess.ID = "one"
	app = ensureSnapshotManager(app)
	if app.deps.snapshotMgr == nil {
		t.Fatal("want manager after successful open")
	}
	if app.deps.snapshotSID != "one" {
		t.Fatalf("snapshotSID = %q", app.deps.snapshotSID)
	}

	app = applyOpt(app, WithSession(&session.Session{ID: "two", Title: "t"}))
	if len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Fatalf("opener calls = %v, want [one two]", got)
	}
	if app.deps.snapshotSID != "two" {
		t.Fatalf("snapshotSID = %q, want two", app.deps.snapshotSID)
	}
}

func TestWithSnapshotOpen_StoresOnDeps(t *testing.T) {
	open := snapshot.OpenFunc(func(string, string) (*snapshot.Manager, error) {
		return stubSnapshotMgr(), nil
	})
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil, WithSnapshotOpen(open))
	if app.deps.snapshotOpen == nil {
		t.Fatal("WithSnapshotOpen must store the func on deps")
	}
}
