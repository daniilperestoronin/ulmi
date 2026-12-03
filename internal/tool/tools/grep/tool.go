// Package grep implements the "grep" tool that searches file contents with regex.
package grep

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

//go:embed description.md
var description string

const (
	toolName          = "grep"
	defaultMaxResults = 200
	maxAllowedResults = 2000
	schema            = `{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"pattern": {
				"type": "string",
				"minLength": 1,
				"description": "Regular expression pattern to search for."
			},
			"path": {
				"type": "string",
				"minLength": 1,
				"description": "File or directory to search in. Defaults to the workspace root."
			},
			"case_insensitive": {
				"type": "boolean",
				"description": "Perform case-insensitive matching. Defaults to false."
			},
			"include": {
				"type": "string",
				"minLength": 1,
				"description": "Glob pattern for file names to include, e.g. '*.go'. Searches all files if omitted."
			},
			"exclude": {
				"type": "string",
				"minLength": 1,
				"description": "Glob pattern for file names to exclude, e.g. '*_test.go'."
			},
			"max_results": {
				"type": "integer",
				"minimum": 1,
				"maximum": 2000,
				"default": 200,
				"description": "Maximum number of matching lines to return. Defaults to 200."
			}
		},
		"required": ["pattern"]
	}`
)

// Tool implements the "grep" content-search capability.
type Tool struct {
	description string
}

// New creates a grep Tool.
func New() *Tool {
	return &Tool{description: tool.MustRenderDescription(description, map[string]string{
		"max_results": strconv.Itoa(defaultMaxResults),
		"max_allowed": strconv.Itoa(maxAllowedResults),
	})}
}

// Name returns the tool identifier.
func (Tool) Name() string { return toolName }

// Schema returns the JSON schema for the tool arguments.
func (Tool) Schema() json.RawMessage { return json.RawMessage(schema) }

// Description returns the tool description shown to the model.
func (t Tool) Description() string { return t.description }

type params struct {
	Pattern         string `json:"pattern"`
	Path            string `json:"path"`
	CaseInsensitive bool   `json:"case_insensitive"`
	Include         string `json:"include"`
	Exclude         string `json:"exclude"`
	MaxResults      int    `json:"max_results"`
}

// Run searches files in p.Path for lines matching p.Pattern.
func (Tool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("invalid params: %w", err)
	}
	if p.Pattern == "" {
		return "", fmt.Errorf("pattern is required")
	}

	searchPath := p.Path
	if searchPath == "" {
		searchPath = tool.WorkspaceFromContext(ctx)
		if searchPath == "" {
			return "", fmt.Errorf("resolve workspace: empty")
		}
	} else {
		searchPath = tool.ResolvePath(ctx, searchPath)
	}

	limit := p.MaxResults
	if limit <= 0 {
		limit = defaultMaxResults
	}
	if limit > maxAllowedResults {
		limit = maxAllowedResults
	}

	regexPattern := p.Pattern
	if p.CaseInsensitive {
		regexPattern = "(?i)" + regexPattern
	}
	re, err := regexp.Compile(regexPattern)
	if err != nil {
		return "", fmt.Errorf("invalid regex %q: %w", p.Pattern, err)
	}

	var results []string
	err = searchPath2(searchPath, re, p.Include, p.Exclude, limit+1, &results)
	if err != nil {
		return "", fmt.Errorf("grep: %w", err)
	}

	if len(results) == 0 {
		return fmt.Sprintf("No matches for %q in %s", p.Pattern, searchPath), nil
	}

	truncated := len(results) > limit
	if truncated {
		results = results[:limit]
	}
	out := strings.Join(results, "\n")
	if truncated {
		out += fmt.Sprintf("\n... (results capped at %d, use a more specific pattern or path)", limit)
	}
	return out, nil
}

func searchPath2(root string, re *regexp.Regexp, include, exclude string, limit int, results *[]string) error {
	info, err := os.Stat(root)
	if err != nil {
		return fmt.Errorf("stat %q: %w", root, err)
	}

	if !info.IsDir() {
		return searchFile(root, re, limit, results)
	}

	return filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil // skip unreadable entries
		}
		if d.IsDir() {
			return nil
		}

		name := d.Name()

		if include != "" {
			ok, matchErr := filepath.Match(include, name)
			if matchErr != nil {
				return fmt.Errorf("invalid include pattern %q: %w", include, matchErr)
			}
			if !ok {
				return nil
			}
		}

		if exclude != "" {
			ok, matchErr := filepath.Match(exclude, name)
			if matchErr != nil {
				return fmt.Errorf("invalid exclude pattern %q: %w", exclude, matchErr)
			}
			if ok {
				return nil
			}
		}

		if len(*results) >= limit {
			return filepath.SkipAll
		}

		return searchFile(path, re, limit, results)
	})
}

func searchFile(path string, re *regexp.Regexp, limit int, results *[]string) error {
	f, err := os.Open(path)
	if err != nil {
		return nil // skip unreadable files silently
	}
	defer f.Close() //nolint:errcheck // read-only file; close error is not actionable

	scanner := bufio.NewScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		if re.MatchString(line) {
			*results = append(*results, fmt.Sprintf("%s:%d:%s", path, lineNum, line))
			if len(*results) >= limit {
				return nil
			}
		}
	}
	return scanner.Err()
}
