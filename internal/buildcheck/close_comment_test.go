package buildcheck_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// ignoredClose matches `_ = x.Close()` and `_ = x.Close(ctx)` including
// selectors like `resp.Body.Close` and `a.turn.Stream.Iter.Close`.
var ignoredClose = regexp.MustCompile(`_ = [\w.]+\.Close\(`)

// ignoredSyncSession matches discarded SyncSession calls (`_ = m.SyncSession(`).
var ignoredSyncSession = regexp.MustCompile(`_ = [\w.]+\.SyncSession\(`)

func TestIgnoredCloseHasComment(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	internal := filepath.Join(root, "internal")
	err := filepath.WalkDir(internal, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		for i, line := range strings.Split(string(data), "\n") {
			if !ignoredClose.MatchString(line) && !ignoredSyncSession.MatchString(line) {
				continue
			}
			if !strings.Contains(line, "//") {
				t.Errorf("%s:%d ignored Close/SyncSession without a justifying comment:\n\t%s", rel, i+1, strings.TrimSpace(line))
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/: %v", err)
	}
}

func TestIgnoredCloseHasComment_WalksInternal(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "internal/buildcheck/close_comment_test.go"))
	if err != nil {
		t.Fatalf("read close_comment_test.go: %v", err)
	}
	src := string(data)
	if !strings.Contains(src, "filepath.WalkDir") {
		t.Fatal("TestIgnoredCloseHasComment must walk internal/, not an allowlist")
	}
	if !strings.Contains(src, `filepath.Join(root, "internal")`) {
		t.Fatal("TestIgnoredCloseHasComment must walk the internal/ tree")
	}
}

func TestIgnoredClosePattern_MatchesCloseWithArgs(t *testing.T) {
	t.Parallel()
	cases := []struct {
		line string
		want bool
	}{
		{`		_ = f.Close()`, true},
		{`		_ = old.Close(ctx)`, true},
		{`		_ = client.Close(ctx) // leftover`, true},
		{`		_ = resp.Body.Close()`, true},
		{`		_ = a.turn.Stream.Iter.Close()`, true},
		{`		_ = res.store.Close()`, true},
		{`		if err := client.Close(ctx); err != nil {`, false},
		{`		return f.Close()`, false},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			t.Parallel()
			got := ignoredClose.MatchString(tc.line)
			if got != tc.want {
				t.Fatalf("MatchString(%q) = %v, want %v", tc.line, got, tc.want)
			}
		})
	}
}

func TestIgnoredSyncSessionPattern_MatchesDiscard(t *testing.T) {
	t.Parallel()
	cases := []struct {
		line string
		want bool
	}{
		{`			_ = m.SyncSession(a.Context(), a.sess.ID)`, true},
		{`	_ = a.deps.taskMgr.SyncSession(a.Context(), a.sess.ID)`, true},
		{`	if err := mgr.SyncSession(ctx, id); err != nil {`, false},
	}
	for _, tc := range cases {
		t.Run(tc.line, func(t *testing.T) {
			t.Parallel()
			got := ignoredSyncSession.MatchString(tc.line)
			if got != tc.want {
				t.Fatalf("MatchString(%q) = %v, want %v", tc.line, got, tc.want)
			}
		})
	}
}
