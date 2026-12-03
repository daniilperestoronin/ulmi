// Package edit implements the "edit" tool that replaces an exact string in a file.
package edit

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

//go:embed description.md
var description string

const (
	toolName = "edit"
	schema   = `{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"path": {
				"type": "string",
				"minLength": 1,
				"description": "Path to the file to edit."
			},
			"old_string": {
				"type": "string",
				"minLength": 1,
				"description": "Exact file text to replace (must appear once). Omit the N| line-number prefix from read; keep exact tabs/spaces."
			},
			"new_string": {
				"type": "string",
				"description": "Replacement text. Do not include the N| prefix from read output."
			}
		},
		"required": ["path", "old_string", "new_string"]
	}`
)

// Tool implements the "edit" string-replacement capability.
type Tool struct {
	description string
}

// New creates an edit Tool.
func New() *Tool {
	return &Tool{description: tool.MustRenderDescription(description, map[string]string{
		"style_rules": tool.StyleRules,
	})}
}

// Name returns the tool identifier.
func (Tool) Name() string { return toolName }

// Schema returns the JSON schema for the edit tool arguments.
func (Tool) Schema() json.RawMessage { return json.RawMessage(schema) }

// Description returns the tool description shown to the model.
func (t Tool) Description() string { return t.description }

type params struct {
	Path      string `json:"path"`
	OldString string `json:"old_string"`
	NewString string `json:"new_string"`
}

// Run performs the replacement and returns a unified-style diff of the change.
func (Tool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	raw = tool.NormalizeArgs(raw, map[string][]string{
		"path":       {"filename", "file", "file_path"},
		"old_string": {"old_str", "old", "search"},
		"new_string": {"new_str", "new", "replace"},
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
	if p.OldString == "" {
		return "", fmt.Errorf("old_string is required")
	}
	if err := tool.RequireRead(ctx, p.Path); err != nil {
		return "", err
	}

	content, err := os.ReadFile(p.Path)
	if err != nil {
		return "", fmt.Errorf("read %q: %w", p.Path, err)
	}

	src := string(content)
	count := strings.Count(src, p.OldString)
	switch count {
	case 0:
		return "", fmt.Errorf("old_string not found in %q", p.Path)
	default:
		if count > 1 {
			return "", fmt.Errorf("old_string appears %d times in %q — provide more surrounding context to make it unique", count, p.Path)
		}
	}

	beforeBlob := tool.CaptureSnapshot(ctx, p.Path, toolName)

	updated := strings.Replace(src, p.OldString, p.NewString, 1)
	// p.Path is ConfinePath-checked; 0644 is the workspace file mode.
	if err := os.WriteFile(p.Path, []byte(updated), 0o644); err != nil {
		return "", fmt.Errorf("write %q: %w", p.Path, err)
	}

	tool.RecordSnapshot(ctx, p.Path, snapshot.OpEdit, beforeBlob, toolName)

	return buildDiff(p.Path, src, p.OldString, p.NewString), nil
}

// buildDiff produces a compact unified-style diff string for display in the TUI.
func buildDiff(path, src, oldStr, newStr string) string {
	oldLines := strings.Split(oldStr, "\n")
	newLines := strings.Split(newStr, "\n")
	start := 1
	if idx := strings.Index(src, oldStr); idx >= 0 {
		start = strings.Count(src[:idx], "\n") + 1
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "--- %s\n+++ %s\n", path, path)
	fmt.Fprintf(&sb, "@@ -%d,%d +%d,%d @@\n", start, len(oldLines), start, len(newLines))
	for _, l := range oldLines {
		fmt.Fprintf(&sb, "- %s\n", l)
	}
	for _, l := range newLines {
		fmt.Fprintf(&sb, "+ %s\n", l)
	}
	return sb.String()
}
