package diff

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GitProvider reads uncommitted changes from a git repository.
type GitProvider struct {
	Root string
}

// DiscoverGitRoot walks upward from cwd to find a git repository root.
func DiscoverGitRoot(cwd string) (string, error) {
	dir, err := filepath.Abs(cwd)
	if err != nil {
		return "", fmt.Errorf("diff: resolve cwd: %w", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("diff: not a git repository")
		}
		dir = parent
	}
}

// WorkingTreeChanges returns staged, unstaged, and untracked file changes vs HEAD.
func (g *GitProvider) WorkingTreeChanges(ctx context.Context) ([]FileChange, error) {
	diffOut, err := runGit(ctx, g.Root, "diff", "HEAD")
	if err != nil {
		return nil, err
	}

	changes := parseUnifiedDiff(diffOut, g.Root)

	untracked, err := runGit(ctx, g.Root, "ls-files", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	for _, rel := range splitNonEmpty(untracked) {
		abs := filepath.Join(g.Root, rel)
		content, readErr := os.ReadFile(abs)
		if readErr != nil {
			continue
		}
		fc := fileChangeFromContent(rel, abs, "", string(content))
		fc.Status = StatusAdded
		changes = append(changes, fc)
	}

	return changes, nil
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(ee.Stderr)))
		}
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}

func parseUnifiedDiff(raw, root string) []FileChange {
	if strings.TrimSpace(raw) == "" {
		return nil
	}

	var changes []FileChange
	for _, chunk := range splitDiffFiles(raw) {
		fc := parseDiffChunk(chunk, root)
		if fc.Path != "" {
			changes = append(changes, fc)
		}
	}
	return changes
}

func splitDiffFiles(raw string) []string {
	lines := strings.Split(raw, "\n")
	var chunks []string
	var cur []string
	for _, line := range lines {
		if strings.HasPrefix(line, "diff --git ") && len(cur) > 0 {
			chunks = append(chunks, strings.Join(cur, "\n"))
			cur = nil
		}
		cur = append(cur, line)
	}
	if len(cur) > 0 {
		chunks = append(chunks, strings.Join(cur, "\n"))
	}
	return chunks
}

func parseDiffChunk(chunk, root string) FileChange {
	lines := strings.Split(chunk, "\n")
	var oldPath, newPath string
	bodyStart := 0
	for i, line := range lines {
		if strings.HasPrefix(line, "--- ") {
			oldPath = strings.TrimSpace(strings.TrimPrefix(line, "--- "))
			if oldPath == "/dev/null" {
				oldPath = ""
			}
		}
		if strings.HasPrefix(line, "+++ ") {
			newPath = strings.TrimSpace(strings.TrimPrefix(line, "+++ "))
			if newPath == "/dev/null" {
				newPath = ""
			}
			bodyStart = i + 1
		}
	}

	path := newPath
	if path == "" {
		path = oldPath
	}
	path = strings.TrimPrefix(path, "a/")
	path = strings.TrimPrefix(path, "b/")
	abs := filepath.Join(root, path)

	status := StatusModified
	if oldPath == "" || oldPath == "/dev/null" {
		status = StatusAdded
	}
	if newPath == "" || newPath == "/dev/null" {
		status = StatusDeleted
	}

	body := strings.Join(lines[bodyStart:], "\n")
	adds, dels := countDiffStats(body)

	fc := FileChange{
		Path:      path,
		AbsPath:   abs,
		Diff:      body,
		Additions: adds,
		Deletions: dels,
		Status:    status,
	}
	if status == StatusDeleted {
		fc.Diff = body
	}
	return fc
}

func fileChangeFromContent(rel, abs, before, after string) FileChange {
	diff, adds, dels := BuildUnified(rel, before, after)
	fc := FileChange{
		Path:      rel,
		AbsPath:   abs,
		Diff:      diff,
		Additions: adds,
		Deletions: dels,
		Status:    StatusModified,
	}
	if before == "" {
		fc.Status = StatusAdded
	}
	if after == "" {
		fc.Status = StatusDeleted
	}
	if isBinaryContent(before) || isBinaryContent(after) {
		fc.IsBinary = true
		fc.Diff = fmt.Sprintf("Binary file changed (%d → %d bytes)", len(before), len(after))
	}
	return fc
}

func countDiffStats(diff string) (adds, dels int) {
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
			adds++
		}
		if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
			dels++
		}
	}
	return adds, dels
}

func splitNonEmpty(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// RelPath returns path relative to workspace when possible.
func RelPath(abs, workspace string) string {
	if workspace == "" {
		return abs
	}
	rel, err := filepath.Rel(workspace, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return abs
	}
	return rel
}
