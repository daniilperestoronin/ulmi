// Package read implements the "read" tool that returns file contents.
package read

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

//go:embed description.md
var description string

const (
	toolName       = "read"
	maxOutputLines = 2000
	maxOutputBytes = 100 * 1024
	maxLineBytes   = 1024 * 1024
	schema         = `{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"path": {
				"type": "string",
				"minLength": 1,
				"description": "Path to the file to read (single file mode). Mutually exclusive with 'paths'."
			},
			"start_line": {
				"type": "integer",
				"minimum": 1,
				"description": "First line to return, 1-indexed (single file mode)."
			},
			"end_line": {
				"type": "integer",
				"minimum": 1,
				"description": "Last line to return, inclusive (single file mode)."
			},
			"paths": {
				"type": "array",
				"description": "Read multiple files at once. Each entry specifies a file and optional line range. Mutually exclusive with 'path'.",
				"items": {
					"type": "object",
					"additionalProperties": false,
					"properties": {
						"path": {
							"type": "string",
							"minLength": 1,
							"description": "Path to the file to read."
						},
						"start_line": {
							"type": "integer",
							"minimum": 1,
							"description": "First line to return (1-indexed). Omit to start from the beginning."
						},
						"end_line": {
							"type": "integer",
							"minimum": 1,
							"description": "Last line to return (inclusive). Omit to read until the end."
						}
					},
					"required": ["path"]
				}
			}
		}
	}`
)

// Tool implements the "read" file-reading capability.
type Tool struct {
	description string
}

// New creates a read Tool.
func New() *Tool {
	return &Tool{description: tool.MustRenderDescription(description, map[string]string{
		"max_lines": strconv.Itoa(maxOutputLines),
		"max_bytes": strconv.Itoa(maxOutputBytes),
	})}
}

// Name returns the tool identifier.
func (Tool) Name() string { return toolName }

// Schema returns the JSON schema for the tool arguments.
func (Tool) Schema() json.RawMessage { return json.RawMessage(schema) }

// Description returns the tool description shown to the model.
func (t Tool) Description() string { return t.description }

type fileSpec struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
}

type params struct {
	fileSpec
	Paths []fileSpec `json:"paths"`
}

// Run reads one or more files and returns their contents.
func (Tool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("invalid params: %w", err)
	}
	if p.Path != "" && len(p.Paths) > 0 {
		return "", fmt.Errorf("'path' and 'paths' are mutually exclusive")
	}

	specs := p.Paths
	if len(specs) == 0 {
		if p.Path == "" {
			return "", fmt.Errorf("either 'path' or 'paths' is required")
		}
		specs = []fileSpec{p.fileSpec}
	}

	if len(specs) == 1 {
		return readFile(ctx, specs[0])
	}

	var sb strings.Builder
	for i, spec := range specs {
		if i > 0 {
			sb.WriteString("\n")
		}
		fmt.Fprintf(&sb, "==> %s <==\n", spec.Path)
		content, err := readFile(ctx, spec)
		if err != nil {
			fmt.Fprintf(&sb, "error: %v\n", err)
			continue
		}
		sb.WriteString(content)
	}
	return sb.String(), nil
}

func readFile(ctx context.Context, spec fileSpec) (string, error) {
	if spec.Path == "" {
		return "", fmt.Errorf("path is required")
	}
	spec.Path = tool.ResolvePath(ctx, spec.Path)

	f, err := os.Open(spec.Path)
	if err != nil {
		return "", fmt.Errorf("open %q: %w", spec.Path, err)
	}
	defer f.Close() //nolint:errcheck // read-only file; close error is not actionable

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), maxLineBytes)
	var sb strings.Builder
	lineNum := 0
	outputLines := 0
	truncatedAt := 0
	for scanner.Scan() {
		lineNum++
		if spec.StartLine > 0 && lineNum < spec.StartLine {
			continue
		}
		if spec.EndLine > 0 && lineNum > spec.EndLine {
			break
		}
		outputLine := fmt.Sprintf("%d|%s\n", lineNum, scanner.Text())
		if outputLines >= maxOutputLines || sb.Len()+len(outputLine) > maxOutputBytes-256 {
			truncatedAt = lineNum
			break
		}
		sb.WriteString(outputLine)
		outputLines++
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("read %q: %w", spec.Path, err)
	}
	// Successful open+scan counts as a read even when the range is empty.
	tool.MarkRead(ctx, spec.Path)
	if sb.Len() == 0 {
		if truncatedAt > 0 {
			return fmt.Sprintf(
				"(output limit reached before line %d; continue with start_line=%d)\n",
				truncatedAt,
				truncatedAt,
			), nil
		}
		return fmt.Sprintf("(file is empty or line range [%d..%d] is out of bounds)\n", spec.StartLine, spec.EndLine), nil
	}
	if truncatedAt > 0 {
		fmt.Fprintf(
			&sb,
			"... (read output capped at %d lines or %d bytes; continue with start_line=%d)\n",
			maxOutputLines,
			maxOutputBytes,
			truncatedAt,
		)
	}
	return sb.String(), nil
}
