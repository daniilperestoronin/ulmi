// Package worktree provides git worktree helpers for isolated sub-agent runs.
package worktree

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// CreateContext adds a new git worktree for an isolated sub-agent session.
// Returns the absolute path to the worktree directory.
func CreateContext(ctx context.Context, repoRoot, branchName, worktreePath string) (string, error) {
	repoRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return "", fmt.Errorf("worktree: resolve repo root: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(worktreePath), 0o755); err != nil {
		return "", fmt.Errorf("worktree: create parent dir: %w", err)
	}
	absPath, err := filepath.Abs(worktreePath)
	if err != nil {
		return "", fmt.Errorf("worktree: resolve path: %w", err)
	}

	args := []string{"worktree", "add", "-B", branchName, absPath}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = repoRoot
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("worktree: git worktree add: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return absPath, nil
}

// RemoveContext deletes a git worktree and its branch.
func RemoveContext(ctx context.Context, repoRoot, worktreePath string) error {
	repoRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return fmt.Errorf("worktree: resolve repo root: %w", err)
	}
	absPath, err := filepath.Abs(worktreePath)
	if err != nil {
		return fmt.Errorf("worktree: resolve path: %w", err)
	}

	cmd := exec.CommandContext(ctx, "git", "worktree", "remove", "--force", absPath)
	cmd.Dir = repoRoot
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("worktree: git worktree remove: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// DefaultPath returns a sibling worktree path for a job ID.
func DefaultPath(repoRoot, jobID string) string {
	base := filepath.Base(repoRoot)
	if base == "" || base == "." {
		base = "repo"
	}
	safeID := strings.ReplaceAll(jobID, "/", "-")
	return filepath.Join(filepath.Dir(repoRoot), fmt.Sprintf("ulmi-wt-%s-%s", base, safeID))
}

// IsGitRepoContext reports whether dir is inside a git repository.
func IsGitRepoContext(ctx context.Context, dir string) bool {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--git-dir")
	return cmd.Run() == nil
}
