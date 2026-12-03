package tool_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestReadTracker_MarkAndHas(t *testing.T) {
	t.Parallel()
	tr := tool.NewReadTracker()
	dir := t.TempDir()
	path := filepath.Join(dir, "a.go")

	if tr.Has(path) {
		t.Fatal("empty tracker should not have path")
	}
	tr.Mark(path)
	if !tr.Has(path) {
		t.Fatal("expected Has after Mark")
	}
	// Relative equivalent after Abs normalization of the same file.
	if !tr.Has(filepath.Clean(path)) {
		t.Fatal("cleaned path should match")
	}
}

func TestEnsureReadTracker_ReusesExisting(t *testing.T) {
	t.Parallel()
	tr := tool.NewReadTracker()
	ctx := tool.WithReadTracker(context.Background(), tr)
	ctx2 := tool.EnsureReadTracker(ctx)
	if tool.ReadTrackerFromContext(ctx2) != tr {
		t.Fatal("EnsureReadTracker should reuse existing tracker")
	}
}

func TestRequireRead_EnforcesWhenTrackerPresent(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "x.go")
	ctx := tool.EnsureReadTracker(t.Context())
	err := tool.RequireRead(ctx, path)
	if !errors.Is(err, tool.ErrNotRead) {
		t.Fatalf("RequireRead before Mark: %v, want ErrNotRead", err)
	}
	tool.MarkRead(ctx, path)
	if err := tool.RequireRead(ctx, path); err != nil {
		t.Fatalf("RequireRead after Mark: %v", err)
	}
}

func TestRequireRead_NoopWithoutTracker(t *testing.T) {
	t.Parallel()
	if err := tool.RequireRead(context.Background(), "/tmp/x"); err != nil {
		t.Fatalf("without tracker: %v", err)
	}
}
