// Package write implements the "write" tool that creates or overwrites a file.
package write

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

//go:embed description.md
var description string

const (
	toolName = "write"
	schema   = `{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"path": {
				"type": "string",
				"minLength": 1,
				"description": "Path of the file to create or overwrite. Aliases: filename, file, file_path."
			},
			"content": {
				"type": "string",
				"description": "Full content to write to the file. Aliases: filecontent, text, body."
			}
		},
		"required": ["path", "content"]
	}`
)

// Tool implements the "write" file-creation capability.
type Tool struct {
	description string
}

// New creates a write Tool.
func New() *Tool {
	return &Tool{description: tool.MustRenderDescription(description, map[string]string{
		"style_rules": tool.StyleRules,
	})}
}

// Name returns the tool identifier.
func (Tool) Name() string { return toolName }

// Schema returns the JSON schema for the tool arguments.
func (Tool) Schema() json.RawMessage { return json.RawMessage(schema) }

// Description returns the tool description shown to the model.
func (t Tool) Description() string { return t.description }

type params struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// Run writes p.Content to p.Path, creating parent directories as needed.
func (Tool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	raw = tool.NormalizeArgs(raw, map[string][]string{
		"path":    {"filename", "file", "file_path"},
		"content": {"filecontent", "text", "body"},
	})
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("invalid params: %w", err)
	}
	if p.Path == "" {
		return "", fmt.Errorf("path is required")
	}
	resolved, err := tool.ConfinePath(ctx, p.Path)
	if err != nil {
		return "", err
	}
	p.Path = resolved

	// Overwriting an existing file requires a prior read in this session.
	if _, err := os.Stat(p.Path); err == nil {
		if err := tool.RequireRead(ctx, p.Path); err != nil {
			return "", err
		}
	}

	if dir := filepath.Dir(p.Path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", fmt.Errorf("create directories %q: %w", dir, err)
		}
	}

	beforeBlob := tool.CaptureSnapshot(ctx, p.Path, toolName)

	// p.Path is ConfinePath-checked; 0644 is the workspace file mode.
	if err := os.WriteFile(p.Path, []byte(p.Content), 0o644); err != nil {
		return "", fmt.Errorf("write %q: %w", p.Path, err)
	}

	tool.RecordSnapshot(ctx, p.Path, snapshot.OpWrite, beforeBlob, toolName)

	return fmt.Sprintf("Written %d bytes to %s", len(p.Content), p.Path), nil
}
