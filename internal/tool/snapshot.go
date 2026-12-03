package tool

import (
	"context"
	"log/slog"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
)

// CaptureSnapshot stores the current file contents when a snapshot.Manager is
// present on ctx. Errors are logged at debug and are never fatal: undo is
// best-effort and must not block the mutation.
func CaptureSnapshot(ctx context.Context, path, toolName string) snapshot.BlobID {
	mgr := snapshot.FromContext(ctx)
	if mgr == nil {
		return ""
	}
	id, err := mgr.Capture(path)
	if err != nil {
		slog.DebugContext(ctx, "snapshot capture failed", "tool", toolName, "path", path, "err", err)
		return ""
	}
	return id
}

// RecordSnapshot appends a journal entry after a mutation. Like
// CaptureSnapshot, failures are logged at debug and do not fail the tool.
func RecordSnapshot(ctx context.Context, path string, op snapshot.Op, before snapshot.BlobID, toolName string) {
	mgr := snapshot.FromContext(ctx)
	if mgr == nil {
		return
	}
	if _, err := mgr.Record(path, op, before, CallIDFromContext(ctx)); err != nil {
		slog.DebugContext(ctx, "snapshot record failed", "tool", toolName, "path", path, "err", err)
	}
}
