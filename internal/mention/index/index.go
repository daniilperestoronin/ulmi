// Package index maintains a fast in-memory file index for @mention autocomplete.
//
// On build it runs "git ls-files --cached --others --exclude-standard" to
// respect .gitignore automatically (consistent with Claude Code, Aider, Cursor).
// For non-git workspaces it falls back to an os.WalkDir with a hardcoded
// ignore list.
package index

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"

	"github.com/sahilm/fuzzy"
)

// defaultIgnore is the fallback ignore list used when git is not available.
var defaultIgnore = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	".next":        true,
	".nuxt":        true,
	"__pycache__":  true,
	".venv":        true,
	"venv":         true,
	".cache":       true,
	".idea":        true,
	".DS_Store":    true,
}

// Entry represents a single file or directory in the workspace.
type Entry struct {
	// Path is the path relative to the workspace root.
	// Directory paths end with a trailing "/".
	Path string
	// IsDir indicates whether the entry is a directory.
	IsDir bool
}

// Index is a thread-safe in-memory index of workspace files and directories.
type Index struct {
	mu      sync.RWMutex
	entries []Entry
	paths   []string // flat string list for fuzzy.Find
	root    string
}

// New creates an empty Index rooted at root.
func New(root string) *Index {
	return &Index{root: root}
}

// Build populates the index. It runs "git ls-files" when possible; otherwise
// falls back to a directory walk. A cancelled ctx returns ctx.Err() without
// replacing the existing entries.
func (idx *Index) Build(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	entries, err := gitFiles(ctx, idx.root)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		entries, err = walkFiles(ctx, idx.root)
		if err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	// Deduplicate and sort.
	seen := make(map[string]bool, len(entries))
	out := entries[:0]
	for _, e := range entries {
		if !seen[e.Path] {
			seen[e.Path] = true
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Path < out[j].Path
	})

	paths := make([]string, len(out))
	for i, e := range out {
		paths[i] = e.Path
	}

	idx.mu.Lock()
	idx.entries = out
	idx.paths = paths
	idx.mu.Unlock()
	return nil
}

// Refresh rebuilds the index in place.
func (idx *Index) Refresh(ctx context.Context) error {
	return idx.Build(ctx)
}

// Search returns up to limit entries whose paths fuzzy-match query.
// When query is empty it returns the first limit entries (alphabetically).
func (idx *Index) Search(query string, limit int) []Entry {
	idx.mu.RLock()
	entries := idx.entries
	paths := idx.paths
	idx.mu.RUnlock()

	if len(entries) == 0 {
		return nil
	}

	if query == "" {
		n := limit
		if n > len(entries) {
			n = len(entries)
		}
		return entries[:n]
	}

	matches := fuzzy.Find(query, paths)
	result := make([]Entry, 0, min(limit, len(matches)))
	for _, m := range matches {
		if len(result) >= limit {
			break
		}
		result = append(result, entries[m.Index])
	}
	return result
}

// gitFiles runs "git ls-files --cached --others --exclude-standard" (with
// NUL-separated output) and returns all files plus their unique parent
// directories as separate entries.
func gitFiles(ctx context.Context, root string) ([]Entry, error) {
	cmd := exec.CommandContext(ctx, "git", "ls-files",
		"--cached", "--others", "--exclude-standard", "-z")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var entries []Entry
	dirs := make(map[string]bool)

	scanner := bufio.NewScanner(bytes.NewReader(out))
	scanner.Split(splitNull)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		p := scanner.Text()
		if p == "" {
			continue
		}
		entries = append(entries, Entry{Path: p, IsDir: false})

		// Register every unique parent directory.
		dir := filepath.ToSlash(filepath.Dir(p))
		for dir != "." && dir != "/" && !dirs[dir] {
			dirs[dir] = true
			entries = append(entries, Entry{Path: dir + "/", IsDir: true})
			dir = filepath.ToSlash(filepath.Dir(dir))
		}
	}
	return entries, scanner.Err()
}

// walkFiles walks root, skipping names in defaultIgnore, and returns
// all files and directories found.
func walkFiles(ctx context.Context, root string) ([]Entry, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var entries []Entry
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if defaultIgnore[d.Name()] {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		if path == root {
			return nil
		}

		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)

		if d.IsDir() {
			entries = append(entries, Entry{Path: rel + "/", IsDir: true})
		} else {
			entries = append(entries, Entry{Path: rel, IsDir: false})
		}
		return nil
	})
	return entries, err
}

// splitNull is a bufio.SplitFunc that splits on NUL bytes (\x00), used to
// parse "git ls-files -z" output.
func splitNull(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	if i := bytes.IndexByte(data, 0); i >= 0 {
		return i + 1, data[:i], nil
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}
