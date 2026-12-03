package tool

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ErrOutsideWorkspace is returned by ConfinePath when the resolved path is
// not the workspace root or a descendant of it.
var ErrOutsideWorkspace = errors.New("path is outside workspace")

type workspaceKey struct{}

// WithWorkspace stores a workspace root in ctx. Tools resolve relative paths
// against this root instead of the process working directory.
func WithWorkspace(ctx context.Context, root string) context.Context {
	if root == "" {
		return ctx
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = root
	}
	return context.WithValue(ctx, workspaceKey{}, abs)
}

// WorkspaceFromContext returns the workspace root stored by WithWorkspace.
// When unset, os.Getwd() is used as a fallback.
func WorkspaceFromContext(ctx context.Context) string {
	if root, ok := ctx.Value(workspaceKey{}).(string); ok && root != "" {
		return root
	}
	cwd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return cwd
}

// ResolvePath joins a tool path against the workspace root when the path is
// relative. Absolute paths are returned unchanged.
//
// Read-only tools (read, grep, glob, list) use ResolvePath so they can still
// inspect absolute paths outside the workspace. Mutating tools must use
// ConfinePath instead.
func ResolvePath(ctx context.Context, path string) string {
	if path == "" {
		return path
	}
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(WorkspaceFromContext(ctx), path)
}

const maxSymlinkFollow = 256

// ConfinePath resolves path against the workspace root and rejects anything
// that is not the root or a descendant of it. Relative paths are joined to
// the workspace (WithWorkspace, or os.Getwd when unset). Absolute paths
// inside the workspace are accepted; absolute paths outside it, `..` escapes,
// and empty paths are rejected.
//
// Symlinks that resolve outside the workspace are rejected. ConfinePath
// follows existing symlink components (including dangling links via Readlink)
// and evaluates the longest existing prefix of a not-yet-created path, so a
// directory symlink that points outside the root cannot be used as an escape.
func ConfinePath(ctx context.Context, path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("path is empty")
	}
	root := WorkspaceFromContext(ctx)
	if root == "" {
		return "", fmt.Errorf("workspace root is unset")
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve workspace %q: %w", root, err)
	}
	rootAbs = filepath.Clean(rootAbs)

	candidate, err := absClean(path, rootAbs)
	if err != nil {
		return "", fmt.Errorf("resolve path %q: %w", path, err)
	}
	if !withinWorkspace(rootAbs, candidate) {
		return "", outsideError(path, rootAbs)
	}

	canonRoot, err := canonicalPath(rootAbs)
	if err != nil {
		return "", fmt.Errorf("resolve workspace %q: %w", root, err)
	}
	canonPath, err := canonicalPath(candidate)
	if err != nil {
		return "", fmt.Errorf("resolve path %q: %w", path, err)
	}
	if !withinWorkspace(canonRoot, canonPath) {
		return "", outsideError(path, rootAbs)
	}
	return candidate, nil
}

func absClean(path, rootAbs string) (string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(rootAbs, path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func outsideError(path, root string) error {
	return fmt.Errorf("path %q is outside workspace %q: %w", path, root, ErrOutsideWorkspace)
}

// withinWorkspace reports whether path is root or a descendant of root.
// Both arguments must already be filepath.Clean results. Comparison is
// lexical: the separator is appended to root so that "/tmp/foo" does not
// match a sibling "/tmp/foobar".
func withinWorkspace(root, path string) bool {
	if path == root {
		return true
	}
	sep := string(filepath.Separator)
	prefix := root
	if !strings.HasSuffix(prefix, sep) {
		prefix += sep
	}
	return strings.HasPrefix(path, prefix)
}

// canonicalPath returns path with existing symlink components resolved.
func canonicalPath(path string) (string, error) {
	cur := path
	for range maxSymlinkFollow {
		fi, err := os.Lstat(cur)
		if err != nil {
			return canonicalMissing(cur, err)
		}
		if fi.Mode()&os.ModeSymlink == 0 {
			return evalOrClean(cur), nil
		}
		next, err := readSymlinkAbs(cur)
		if err != nil {
			return "", err
		}
		cur = next
	}
	return "", fmt.Errorf("too many symlinks resolving %q", path)
}

func canonicalMissing(path string, statErr error) (string, error) {
	parent := filepath.Dir(path)
	if parent == path {
		abs, err := filepath.Abs(path)
		if err != nil {
			return "", fmt.Errorf("resolve %q: %w", path, statErr)
		}
		return filepath.Clean(abs), nil
	}
	canonParent, err := canonicalPath(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(canonParent, filepath.Base(path)), nil
}

func evalOrClean(path string) string {
	eval, err := filepath.EvalSymlinks(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return eval
}

func readSymlinkAbs(path string) (string, error) {
	target, err := os.Readlink(path)
	if err != nil {
		return "", fmt.Errorf("read symlink %q: %w", path, err)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", fmt.Errorf("resolve symlink %q: %w", path, err)
	}
	return filepath.Clean(abs), nil
}
