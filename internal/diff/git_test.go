package diff_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/diff"
)

func TestGitProvider_WorkingTreeChanges(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")

	file := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(file, []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "hello.txt")
	runGit(t, dir, "commit", "-m", "init")

	if err := os.WriteFile(file, []byte("hello world\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	gp := &diff.GitProvider{Root: dir}
	changes, err := gp.WorkingTreeChanges(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 1 {
		t.Fatalf("changes = %d; want 1", len(changes))
	}
	if changes[0].Additions == 0 && changes[0].Deletions == 0 {
		t.Fatalf("expected non-zero stats: %+v", changes[0])
	}
}

func TestGitProvider_WorkingTreeChanges_Untracked(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("ok\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "tracked.txt")
	runGit(t, dir, "commit", "-m", "init")
	if err := os.WriteFile(filepath.Join(dir, "loose.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	gp := &diff.GitProvider{Root: dir}
	changes, err := gp.WorkingTreeChanges(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range changes {
		if c.Path == "loose.txt" || strings.HasSuffix(c.AbsPath, "loose.txt") {
			if c.Status != diff.StatusAdded {
				t.Fatalf("untracked status = %q, want added", c.Status)
			}
			found = true
		}
	}
	if !found {
		t.Fatalf("missing untracked loose.txt in %+v", changes)
	}
}

func TestGitProvider_WorkingTreeChanges_Canceled(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	gp := &diff.GitProvider{Root: t.TempDir()}
	_, err := gp.WorkingTreeChanges(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("WorkingTreeChanges: %v", err)
	}
}

func TestDiscoverGitRoot_FindsRepoAndRejectsPlainDir(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}

	plain := t.TempDir()
	if _, err := diff.DiscoverGitRoot(plain); err == nil {
		t.Fatal("expected error for non-git directory")
	}

	root := t.TempDir()
	runGit(t, root, "init")
	nested := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := diff.DiscoverGitRoot(nested)
	if err != nil {
		t.Fatalf("DiscoverGitRoot: %v", err)
	}
	want, err := filepath.EvalSymlinks(root)
	if err != nil {
		want = root
	}
	got, err = filepath.EvalSymlinks(got)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	if got != want {
		t.Fatalf("root = %q, want %q", got, want)
	}
}

func TestRelPath(t *testing.T) {
	t.Parallel()
	cases := []struct {
		abs, workspace, want string
	}{
		{"/repo/a.go", "", "/repo/a.go"},
		{"/repo/a.go", "/repo", "a.go"},
		{"/other/a.go", "/repo", "/other/a.go"},
	}
	for _, tc := range cases {
		if got := diff.RelPath(tc.abs, tc.workspace); got != tc.want {
			t.Errorf("RelPath(%q, %q) = %q, want %q", tc.abs, tc.workspace, got, tc.want)
		}
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", args[0], err, out)
	}
}
