package permission

import (
	"path/filepath"
	"strings"
)

// matchPattern reports whether subject matches pattern.
//
// Matching strategies (tried in order):
//  1. Exact string equality.
//  2. Standard filepath.Match glob (handles *.go, ?.md, etc.).
//  3. Double-star recursive glob (handles **/*.go, internal/**).
//  4. Shell-style glob where '*' matches any character sequence including
//     spaces and path separators — useful for command patterns like "rm *".
//  5. Prefix match — handles prefix patterns like "rm -rf".
func matchPattern(pattern, subject string) bool {
	if pattern == "" || subject == "" {
		return false
	}

	// 1. Exact match.
	if pattern == subject {
		return true
	}

	// 2. Standard glob (no recursive **).
	if !strings.Contains(pattern, "**") {
		ok, err := filepath.Match(pattern, subject)
		if err == nil && ok {
			return true
		}
		// Also try against the basename (e.g. pattern "*.go" vs "/abs/path/main.go").
		base := filepath.Base(subject)
		if base != subject {
			ok, err = filepath.Match(pattern, base)
			if err == nil && ok {
				return true
			}
		}
	}

	// 3. Double-star recursive glob.
	if strings.Contains(pattern, "**") {
		if doubleStarMatch(filepath.ToSlash(pattern), filepath.ToSlash(subject)) {
			return true
		}
	}

	// 4. Shell-style glob: '*' matches any sequence including spaces and '/'.
	// This is the natural interpretation for command patterns like "rm *" or "sudo *".
	if strings.ContainsAny(pattern, "*?") {
		if shellGlobMatch(pattern, subject) {
			return true
		}
	}

	// 5. Prefix match — handles "rm -rf" matching "rm -rf /important".
	if strings.HasPrefix(subject, pattern) {
		return true
	}

	return false
}

// shellGlobMatch matches pattern against str where:
//   - '*' matches any sequence of characters (including none, spaces, and '/').
//   - '?' matches exactly one character.
func shellGlobMatch(pattern, str string) bool {
	for len(pattern) > 0 {
		switch pattern[0] {
		case '*':
			// Skip consecutive stars.
			for len(pattern) > 0 && pattern[0] == '*' {
				pattern = pattern[1:]
			}
			if len(pattern) == 0 {
				return true // trailing * matches everything
			}
			// Try matching the rest of the pattern at each position.
			for i := 0; i <= len(str); i++ {
				if shellGlobMatch(pattern, str[i:]) {
					return true
				}
			}
			return false
		case '?':
			if len(str) == 0 {
				return false
			}
			pattern = pattern[1:]
			str = str[1:]
		default:
			if len(str) == 0 || pattern[0] != str[0] {
				return false
			}
			pattern = pattern[1:]
			str = str[1:]
		}
	}
	return len(str) == 0
}

// doubleStarMatch recursively matches pattern containing "**" against str.
// "**" expands to match any number of path segments (including zero).
func doubleStarMatch(pattern, str string) bool {
	if pattern == "**" {
		return true
	}

	idx := strings.Index(pattern, "**")
	if idx == -1 {
		ok, err := filepath.Match(pattern, str)
		return err == nil && ok
	}

	prefix := pattern[:idx]
	suffix := strings.TrimPrefix(pattern[idx+2:], "/")

	if prefix != "" {
		if !strings.HasPrefix(str, prefix) {
			return false
		}
		str = str[len(prefix):]
	}

	if suffix == "" {
		return true
	}

	// Try matching suffix against every tail of str.
	parts := strings.SplitAfter(str, "/")
	for i := range parts {
		tail := strings.Join(parts[i:], "")
		if doubleStarMatch(suffix, tail) {
			return true
		}
	}
	return false
}
