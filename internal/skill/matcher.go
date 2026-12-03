package skill

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Match returns the subset of skills whose glob patterns match at least one
// of the given file paths.
//
// paths should be relative or absolute paths to the files currently in context
// (e.g. files accessed by tools during the conversation).
//
// The returned slice is sorted by descending Priority so higher-priority skills
// are injected first.
func Match(skills []Skill, paths []string) []Skill {
	var matched []Skill
	for _, s := range skills {
		if matchesAny(s.Globs, paths) {
			matched = append(matched, s)
		}
	}
	sort.Slice(matched, func(i, j int) bool {
		return matched[i].Priority > matched[j].Priority
	})
	return matched
}

// matchesAny reports whether any glob in globs matches any path in paths.
func matchesAny(globs, paths []string) bool {
	for _, g := range globs {
		for _, p := range paths {
			if MatchGlob(g, filepath.ToSlash(p)) {
				return true
			}
		}
	}
	return false
}

// MatchGlob reports whether path matches the glob pattern.
//
// Pattern syntax is a superset of filepath.Match:
//   - "**" matches zero or more path segments (including zero)
//   - All other patterns follow filepath.Match semantics
//   - Paths are normalised to forward slashes before matching
func MatchGlob(pattern, path string) bool {
	p := filepath.ToSlash(pattern)
	f := filepath.ToSlash(path)
	return matchParts(strings.Split(p, "/"), strings.Split(f, "/"))
}

// matchParts recursively matches pattern segments against path segments.
func matchParts(patParts, fileParts []string) bool {
	for len(patParts) > 0 {
		pat := patParts[0]
		patParts = patParts[1:]

		if pat == "**" {
			// ** matches zero or more path segments.
			// Try consuming 0, 1, 2, … segments from the path.
			for i := 0; i <= len(fileParts); i++ {
				if matchParts(patParts, fileParts[i:]) {
					return true
				}
			}
			return false
		}

		if len(fileParts) == 0 {
			return false
		}

		ok, _ := filepath.Match(pat, fileParts[0])
		if !ok {
			return false
		}
		fileParts = fileParts[1:]
	}
	return len(fileParts) == 0
}

// MatchForAutoActivation returns skills whose globs match paths and are eligible
// for automatic activation (not yet active, has globs, not explicit-only).
func MatchForAutoActivation(skills []Skill, paths []string, isActivated func(string) bool) []Skill {
	var matched []Skill
	for _, s := range skills {
		if isActivated(s.Name) || s.DisableModelInvocation || len(s.Globs) == 0 {
			continue
		}
		if matchesAny(s.Globs, paths) {
			matched = append(matched, s)
		}
	}
	sort.Slice(matched, func(i, j int) bool {
		return matched[i].Priority > matched[j].Priority
	})
	return matched
}

// InjectIntoPrompt prepends activated skill bodies to the system prompt.
//
// Deprecated: prefer Catalog.Inject for the full catalog + active layout.
func InjectIntoPrompt(prompt string, skills []Skill) string {
	if len(skills) == 0 {
		return prompt
	}
	var sb strings.Builder
	sb.WriteString(InjectActive(skills))
	sb.WriteString("---\n\n")
	sb.WriteString(prompt)
	return sb.String()
}

// ScanWorkspace walks root up to maxDepth levels deep and returns relative
// paths of all regular files found.
//
// This is used to pre-compute which skills are relevant when the TUI starts,
// before the agent has accessed any files explicitly.
//
// maxDepth 0 means only immediate children of root.
func ScanWorkspace(root string, maxDepth int) ([]string, error) {
	var paths []string
	rootClean := filepath.Clean(root)

	err := fs.WalkDir(os.DirFS(rootClean), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable entries
		}
		if d.IsDir() {
			// Skip hidden directories and common non-code directories.
			name := d.Name()
			if name != "." && (strings.HasPrefix(name, ".") ||
				name == "node_modules" || name == "vendor" || name == "__pycache__") {
				return fs.SkipDir
			}
			// Enforce depth limit.
			depth := strings.Count(path, "/")
			if depth >= maxDepth {
				return fs.SkipDir
			}
			return nil
		}
		paths = append(paths, path)
		return nil
	})
	return paths, err
}
