// Package delete implements the "delete" tool that removes a file or empty directory.
package delete

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

//go:embed description.md
var description string

const (
	toolName = "delete"
	schema   = `{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"path": {
				"type": "string",
				"minLength": 1,
				"description": "Path to the file or empty directory to delete."
			}
		},
		"required": ["path"]
	}`
)

// Tool implements the "delete" file-removal capability.
type Tool struct{}

// New creates a delete Tool.
func New() *Tool { return &Tool{} }

// Name returns the tool identifier.
func (Tool) Name() string { return toolName }

// Schema returns the JSON schema for the delete tool arguments.
func (Tool) Schema() json.RawMessage { return json.RawMessage(schema) }

// Description returns the tool description shown to the model.
func (Tool) Description() string { return description }

type params struct {
	Path string `json:"path"`
}

// Run removes the file (or empty directory) at p.Path.
func (Tool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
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

	if _, err := os.Stat(p.Path); err != nil {
		return "", fmt.Errorf("stat %q: %w", p.Path, err)
	}

	beforeBlob := tool.CaptureSnapshot(ctx, p.Path, toolName)

	// p.Path is ConfinePath-checked; this is the only delete gate besides Ask.
	if err := os.Remove(p.Path); err != nil {
		return "", fmt.Errorf("delete %q: %w", p.Path, err)
	}

	tool.RecordSnapshot(ctx, p.Path, snapshot.OpDelete, beforeBlob, toolName)

	return fmt.Sprintf("Deleted %s", p.Path), nil
}
