package index_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/mention/index"
)

// makeWorkspace creates a temp directory with the given relative file paths and
// returns its path plus a cleanup function.
func makeWorkspace(t *testing.T, files ...string) (root string, cleanup func()) {
	t.Helper()
	root = t.TempDir()
	for _, f := range files {
		full := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, func() { _ = os.RemoveAll(root) }
}

func TestBuild_CanceledContext(t *testing.T) {
	t.Parallel()
	root, cleanup := makeWorkspace(t, "main.go", "internal/foo.go")
	defer cleanup()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	idx := index.New(root)
	err := idx.Build(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Build: %v, want context.Canceled", err)
	}
	if got := idx.Search("", 10); len(got) != 0 {
		t.Fatalf("cancelled Build must not populate the index, got %v", got)
	}
}

func TestBuild_WalkFallback(t *testing.T) {
	// This workspace is not a git repo so the index falls back to WalkDir.
	root, cleanup := makeWorkspace(t,
		"main.go",
		"internal/foo/bar.go",
		"README.md",
	)
	defer cleanup()

	idx := index.New(root)
	if err := idx.Build(context.Background()); err != nil {
		t.Fatalf("Build: %v", err)
	}

	entries := idx.Search("", 100)
	paths := make(map[string]bool, len(entries))
	for _, e := range entries {
		paths[e.Path] = true
	}

	wantFiles := []string{"main.go", "internal/foo/bar.go", "README.md"}
	for _, want := range wantFiles {
		if !paths[want] {
			t.Errorf("expected %q in index, not found; entries: %v", want, entries)
		}
	}
	// Parent directories should also be indexed.
	if !paths["internal/"] {
		t.Errorf("expected directory 'internal/' in index")
	}
	if !paths["internal/foo/"] {
		t.Errorf("expected directory 'internal/foo/' in index")
	}
}

func TestSearch_EmptyQuery(t *testing.T) {
	root, cleanup := makeWorkspace(t, "a.go", "b.go", "c.go")
	defer cleanup()

	idx := index.New(root)
	if err := idx.Build(context.Background()); err != nil {
		t.Fatalf("Build: %v", err)
	}

	results := idx.Search("", 2)
	if len(results) != 2 {
		t.Errorf("expected 2 results for limit=2, got %d", len(results))
	}
}

func TestSearch_FuzzyMatch(t *testing.T) {
	root, cleanup := makeWorkspace(t,
		"internal/tui/app.go",
		"internal/tui/ui/chat/chat.go",
		"cmd/main.go",
	)
	defer cleanup()

	idx := index.New(root)
	if err := idx.Build(context.Background()); err != nil {
		t.Fatalf("Build: %v", err)
	}

	// "app" should match "internal/tui/app.go" with high relevance.
	results := idx.Search("app", 10)
	if len(results) == 0 {
		t.Fatal("expected at least one result for query 'app'")
	}
	found := false
	for _, r := range results {
		if r.Path == "internal/tui/app.go" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("'internal/tui/app.go' not found in results for query 'app'; results: %v", results)
	}
}

func TestSearch_LimitRespected(t *testing.T) {
	root, cleanup := makeWorkspace(t, "a.go", "b.go", "c.go", "d.go", "e.go")
	defer cleanup()

	idx := index.New(root)
	if err := idx.Build(context.Background()); err != nil {
		t.Fatalf("Build: %v", err)
	}

	results := idx.Search("", 3)
	if len(results) > 3 {
		t.Errorf("expected at most 3 results, got %d", len(results))
	}
}

func TestBuild_DefaultIgnoreSkipped(t *testing.T) {
	root, cleanup := makeWorkspace(t,
		"main.go",
		"node_modules/lodash/index.js", // should be skipped
		"vendor/github.com/foo/bar.go", // should be skipped
	)
	defer cleanup()

	idx := index.New(root)
	if err := idx.Build(context.Background()); err != nil {
		t.Fatalf("Build: %v", err)
	}

	entries := idx.Search("", 100)
	for _, e := range entries {
		if e.Path == "node_modules/lodash/index.js" {
			t.Errorf("node_modules should be excluded from index")
		}
		if e.Path == "vendor/github.com/foo/bar.go" {
			t.Errorf("vendor/ should be excluded from index")
		}
	}
}

func TestRefresh_PicksUpNewFile(t *testing.T) {
	root, cleanup := makeWorkspace(t, "existing.go")
	defer cleanup()

	idx := index.New(root)
	if err := idx.Build(context.Background()); err != nil {
		t.Fatalf("Build: %v", err)
	}

	// Add a new file and refresh.
	newFile := filepath.Join(root, "new.go")
	if err := os.WriteFile(newFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := idx.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	results := idx.Search("", 100)
	found := false
	for _, r := range results {
		if r.Path == "new.go" {
			found = true
			break
		}
	}
	if !found {
		t.Error("new.go not found after Refresh")
	}
}
