package worktree_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/worktree"
)

func initGitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hi"), 0o644); err != nil {
		t.Fatalf("write readme: %v", err)
	}
	runGit(t, dir, "add", "README.md")
	runGit(t, dir, "commit", "-m", "init")
	return dir
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(context.Background(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s in %s: %v: %s", strings.Join(args, " "), dir, err, out)
	}
}

func TestDefaultPath(t *testing.T) {
	got := worktree.DefaultPath("/home/user/myproject", "job-123")
	if !strings.Contains(got, "ulmi-wt-myproject-job-123") {
		t.Errorf("path = %q", got)
	}
}

func TestIsGitRepo(t *testing.T) {
	repo := initGitRepo(t)
	if !worktree.IsGitRepoContext(context.Background(), repo) {
		t.Fatal("expected git repo")
	}
	if worktree.IsGitRepoContext(context.Background(), t.TempDir()) {
		t.Fatal("expected non-repo")
	}
}

func TestCreateAndRemove(t *testing.T) {
	repo := initGitRepo(t)
	wtPath := filepath.Join(t.TempDir(), "wt-test")
	created, err := worktree.CreateContext(context.Background(), repo, "ulmi/test-branch", wtPath)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := os.Stat(filepath.Join(created, "README.md")); err != nil {
		t.Fatalf("README missing in worktree: %v", err)
	}
	if err := worktree.RemoveContext(context.Background(), repo, created); err != nil {
		t.Fatalf("Remove: %v", err)
	}
}

func TestCreateContext_Canceled(t *testing.T) {
	t.Parallel()
	repo := initGitRepo(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := worktree.CreateContext(ctx, repo, "ulmi/cancel", filepath.Join(t.TempDir(), "wt"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("CreateContext: %v, want context.Canceled", err)
	}
}
