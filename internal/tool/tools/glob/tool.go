// Package glob implements the "glob" tool that finds files matching a pattern.
package glob

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

//go:embed description.md
var description string

const (
	toolName   = "glob"
	maxResults = 1000
	schema     = `{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"pattern": {
				"type": "string",
				"minLength": 1,
				"description": "Glob pattern to match files, e.g. '**/*.go' or 'src/**/*.ts'. Supports '**' for recursive matching."
			},
			"base_dir": {
				"type": "string",
				"minLength": 1,
				"description": "Base directory to search from. Defaults to current working directory."
			}
		},
		"required": ["pattern"]
	}`
)

// Tool implements the "glob" file-search capability.
type Tool struct {
	description string
}

// New creates a glob Tool.
func New() *Tool {
	return &Tool{description: tool.MustRenderDescription(description, map[string]string{
		"max_results": strconv.Itoa(maxResults),
	})}
}

// Name returns the tool identifier.
func (Tool) Name() string { return toolName }

// Schema returns the JSON schema for the tool arguments.
func (Tool) Schema() json.RawMessage { return json.RawMessage(schema) }

// Description returns the tool description shown to the model.
func (t Tool) Description() string { return t.description }

type params struct {
	Pattern string `json:"pattern"`
	BaseDir string `json:"base_dir"`
}

// Run walks the base directory and returns all paths matching the glob pattern.
func (Tool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("invalid params: %w", err)
	}
	if p.Pattern == "" {
		return "", fmt.Errorf("pattern is required")
	}

	baseDir := p.BaseDir
	if baseDir == "" {
		baseDir = tool.WorkspaceFromContext(ctx)
	} else {
		baseDir = tool.ResolvePath(ctx, baseDir)
	}

	matches, err := walkGlob(baseDir, p.Pattern)
	if err != nil {
		return "", fmt.Errorf("glob %q: %w", p.Pattern, err)
	}

	if len(matches) == 0 {
		return fmt.Sprintf("No files matched pattern %q in %s", p.Pattern, baseDir), nil
	}

	truncated := len(matches) > maxResults
	if truncated {
		matches = matches[:maxResults]
	}
	output := strings.Join(matches, "\n")
	if truncated {
		output += fmt.Sprintf(
			"\n... (results capped at %d paths; use a narrower pattern or base_dir)",
			maxResults,
		)
	}
	return output, nil
}

// walkGlob recursively walks baseDir and collects paths matching pattern.
// The pattern is matched against the path relative to baseDir.
func walkGlob(baseDir, pattern string) ([]string, error) {
	var matches []string

	err := filepath.WalkDir(baseDir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // skip unreadable entries
		}
		if d.IsDir() {
			return nil
		}

		rel, relErr := filepath.Rel(baseDir, path)
		if relErr != nil {
			return nil
		}

		// Match against both the relative path and just the filename,
		// so patterns like "*.go" work without the full "**/" prefix.
		ok, matchErr := filepath.Match(pattern, rel)
		if matchErr != nil {
			return fmt.Errorf("invalid pattern %q: %w", pattern, matchErr)
		}

		if !ok {
			// Also try matching just the filename for simple patterns.
			ok, matchErr = filepath.Match(pattern, d.Name())
			if matchErr != nil {
				return fmt.Errorf("invalid pattern %q: %w", pattern, matchErr)
			}
		}

		if !ok {
			// Handle ** patterns manually: split the pattern and match each segment.
			ok = matchDoubleStarPattern(pattern, rel)
		}

		if ok {
			matches = append(matches, path)
			if len(matches) > maxResults {
				return filepath.SkipAll
			}
		}
		return nil
	})

	return matches, err
}

// matchDoubleStarPattern matches a path against a pattern containing "**".
// "**" matches any number of path segments (including zero).
func matchDoubleStarPattern(pattern, path string) bool {
	// Normalise separators.
	pattern = filepath.ToSlash(pattern)
	path = filepath.ToSlash(path)

	return doubleStarMatch(pattern, path)
}

// doubleStarMatch is a recursive matcher supporting "**".
func doubleStarMatch(pattern, str string) bool {
	if pattern == "" {
		return str == ""
	}
	if pattern == "**" {
		return true
	}

	// Split on first "**".
	idx := strings.Index(pattern, "**")
	if idx == -1 {
		// No "**" — use standard filepath.Match.
		ok, err := filepath.Match(pattern, str)
		return err == nil && ok
	}

	prefix := pattern[:idx]   // everything before **
	suffix := pattern[idx+2:] // everything after **
	suffix = strings.TrimPrefix(suffix, "/")

	// prefix must match the start of str.
	if prefix != "" {
		if !strings.HasPrefix(str, prefix) {
			return false
		}
		str = str[len(prefix):]
	}

	if suffix == "" {
		return true
	}

	// Try matching suffix against every possible tail of str.
	parts := strings.SplitAfter(str, "/")
	for i := range parts {
		tail := strings.Join(parts[i:], "")
		if doubleStarMatch(suffix, tail) {
			return true
		}
	}
	return false
}
