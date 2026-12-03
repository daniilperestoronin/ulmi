package tool

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
)

type readTrackerKey struct{}

// ReadTracker records absolute paths successfully read via the read tool so
// edit/write can require a prior read in the same session context.
type ReadTracker struct {
	mu    sync.RWMutex
	paths map[string]struct{}
}

// NewReadTracker creates an empty path tracker.
func NewReadTracker() *ReadTracker {
	return &ReadTracker{paths: make(map[string]struct{})}
}

// Mark records that path was read. Relative paths are cleaned; empty paths are ignored.
func (t *ReadTracker) Mark(path string) {
	if t == nil || path == "" {
		return
	}
	abs := normalizeTrackedPath(path)
	t.mu.Lock()
	t.paths[abs] = struct{}{}
	t.mu.Unlock()
}

// Has reports whether path was previously Marked.
func (t *ReadTracker) Has(path string) bool {
	if t == nil || path == "" {
		return false
	}
	abs := normalizeTrackedPath(path)
	t.mu.RLock()
	_, ok := t.paths[abs]
	t.mu.RUnlock()
	return ok
}

// WithReadTracker stores tracker in ctx for read/edit/write tools.
func WithReadTracker(ctx context.Context, tracker *ReadTracker) context.Context {
	if tracker == nil {
		return ctx
	}
	return context.WithValue(ctx, readTrackerKey{}, tracker)
}

// ReadTrackerFromContext returns the session read tracker, or nil.
func ReadTrackerFromContext(ctx context.Context) *ReadTracker {
	t, _ := ctx.Value(readTrackerKey{}).(*ReadTracker)
	return t
}

// EnsureReadTracker returns ctx with a ReadTracker, creating one when missing.
// Call once before parallel tool dispatch so all calls share the same tracker.
func EnsureReadTracker(ctx context.Context) context.Context {
	if ReadTrackerFromContext(ctx) != nil {
		return ctx
	}
	return WithReadTracker(ctx, NewReadTracker())
}

// MarkRead records a successful read when a tracker is present.
func MarkRead(ctx context.Context, path string) {
	if t := ReadTrackerFromContext(ctx); t != nil {
		t.Mark(path)
	}
}

// ErrNotRead is returned by RequireRead when a tracker is present and the
// path has not been Marked in this session.
var ErrNotRead = errors.New("file has not been read")

// RequireRead errors when a tracker is present and path has not been read yet.
func RequireRead(ctx context.Context, path string) error {
	t := ReadTrackerFromContext(ctx)
	if t == nil || t.Has(path) {
		return nil
	}
	return fmt.Errorf("%w: file %q has not been read in this session; call `read` on it before editing or overwriting", ErrNotRead, path)
}

func normalizeTrackedPath(path string) string {
	cleaned := filepath.Clean(path)
	if abs, err := filepath.Abs(cleaned); err == nil {
		return abs
	}
	return cleaned
}
