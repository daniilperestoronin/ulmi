package tool_test

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/snapshot/cas"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func withDebugLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	prev := slog.Default()
	buf := &bytes.Buffer{}
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

func TestCaptureSnapshot_NoManager(t *testing.T) {
	t.Parallel()
	if id := tool.CaptureSnapshot(context.Background(), "x", "write"); id != "" {
		t.Fatalf("CaptureSnapshot without manager = %q", id)
	}
}

func TestRecordSnapshot_NoManager(t *testing.T) {
	t.Parallel()
	tool.RecordSnapshot(context.Background(), "x", snapshot.OpWrite, "", "write")
}

func TestCaptureAndRecordSnapshot_Success(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := cas.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open cas: %v", err)
	}
	mgr := snapshot.New(store, snapshot.ManagerConfig{WorkspaceRoot: root})
	path := filepath.Join(root, "f.txt")
	if err := os.WriteFile(path, []byte("old"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	ctx := snapshot.WithManager(tool.WithCallID(context.Background(), "call-1"), mgr)

	before := tool.CaptureSnapshot(ctx, path, "write")
	if before == "" {
		t.Fatal("expected before blob")
	}
	if err := os.WriteFile(path, []byte("new"), 0o644); err != nil {
		t.Fatalf("mutate: %v", err)
	}
	tool.RecordSnapshot(ctx, path, snapshot.OpWrite, before, "write")

	hist, err := mgr.History(snapshot.ListOptions{})
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(hist) != 1 {
		t.Fatalf("history len = %d, want 1", len(hist))
	}
	if hist[0].Op != snapshot.OpWrite || hist[0].BeforeBlob != before {
		t.Errorf("entry = %+v", hist[0])
	}
	if hist[0].ToolMessageID != "call-1" {
		t.Errorf("ToolMessageID = %q, want call-1", hist[0].ToolMessageID)
	}
}

func TestCaptureAndRecordSnapshot_LogsPolicyError(t *testing.T) {
	store, err := cas.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open cas: %v", err)
	}
	mgr := snapshot.New(store, snapshot.ManagerConfig{WorkspaceRoot: t.TempDir()})
	path := filepath.Join(t.TempDir(), "outside.txt")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	buf := withDebugLogs(t)
	ctx := snapshot.WithManager(context.Background(), mgr)

	if id := tool.CaptureSnapshot(ctx, path, "edit"); id != "" {
		t.Fatalf("capture outside workspace = %q", id)
	}
	tool.RecordSnapshot(ctx, path, snapshot.OpEdit, "", "edit")
	logs := buf.String()
	if !strings.Contains(logs, "snapshot capture failed") {
		t.Errorf("expected capture log, got %q", logs)
	}
	if !strings.Contains(logs, "snapshot record failed") {
		t.Errorf("expected record log, got %q", logs)
	}
}
