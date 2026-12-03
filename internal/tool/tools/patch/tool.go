// Package patch implements the "patch" tool that applies unified diffs to files.
//
// # Tool input
//
//	{
//	    "patch":  "<unified diff content>",
//	    "path":   "optional/override/path",  // overrides the path in the diff header
//	    "fuzz":   2                           // optional fuzz factor (default 2)
//	}
//
// When path is omitted the tool applies every FilePatch contained in the diff to
// its respective file (multi-file patches are supported).
//
// # Snapshot integration
//
// Pre-mutation state is captured via snapshot.Manager when one is present in
// the context (consistent with the write and edit tools).
package patch

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

//go:embed description.md
var description string

const toolName = "patch"

const schema = `{
	"type": "object",
	"additionalProperties": false,
	"properties": {
		"patch": {
			"type": "string",
			"minLength": 1,
			"description": "Unified diff content to apply (output of diff -u or git diff)."
		},
		"path": {
			"type": "string",
			"minLength": 1,
			"description": "Optional: file path to patch. Overrides the path in the diff header. Required when the diff header contains a/ b/ prefixes that don't match the real paths."
		},
		"fuzz": {
			"type": "integer",
			"description": "Maximum number of lines to search around the expected hunk position (default 2). Set to 0 to require exact positions.",
			"default": 2,
			"minimum": 0,
			"maximum": 10
		}
	},
	"required": ["patch"]
}`

type params struct {
	Patch string `json:"patch"`
	Path  string `json:"path,omitempty"`
	Fuzz  *int   `json:"fuzz,omitempty"`
}

// Tool implements the "patch" capability.
type Tool struct{}

// New creates a patch Tool.
func New() *Tool { return &Tool{} }

// Name returns the tool identifier.
func (Tool) Name() string { return toolName }

// Schema returns the JSON schema for the tool arguments.
func (Tool) Schema() json.RawMessage { return json.RawMessage(schema) }

// Description returns the tool description shown to the model.
func (Tool) Description() string { return description }

// Run parses the unified diff and applies it to the target file(s).
func (Tool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("patch: invalid params: %w", err)
	}
	if strings.TrimSpace(p.Patch) == "" {
		return "", fmt.Errorf("patch: 'patch' field is required and must not be empty")
	}

	fuzz := DefaultFuzzFactor
	if p.Fuzz != nil {
		if *p.Fuzz < 0 {
			return "", fmt.Errorf("patch: fuzz must be >= 0")
		}
		fuzz = *p.Fuzz
	}

	patches, err := Parse(p.Patch)
	if err != nil {
		return "", err
	}

	// If an explicit path override is given, apply only the first FilePatch
	// (the model supplies one diff for one file in this mode).
	if p.Path != "" {
		if len(patches) == 0 {
			return "", fmt.Errorf("patch: no hunks found in diff")
		}
		fp := patches[0]
		target, cerr := tool.ConfinePath(ctx, p.Path)
		if cerr != nil {
			return "", cerr
		}
		fp.OldName = target
		fp.NewName = target
		return applyOne(ctx, fp, target, fuzz)
	}

	// Multi-file mode: apply every FilePatch to its declared path.
	var sb strings.Builder
	for _, fp := range patches {
		target, cerr := tool.ConfinePath(ctx, fp.TargetPath())
		if cerr != nil {
			return sb.String(), cerr
		}
		msg, err := applyOne(ctx, fp, target, fuzz)
		if err != nil {
			return sb.String(), err
		}
		sb.WriteString(msg)
		sb.WriteByte('\n')
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// applyOne applies fp to path with snapshot bookkeeping.
func applyOne(ctx context.Context, fp FilePatch, path string, fuzz int) (string, error) {
	var beforeBlob snapshot.BlobID
	if !fp.IsCreation() {
		beforeBlob = tool.CaptureSnapshot(ctx, path, toolName)
	}

	res, err := ApplyFilePatch(fp, path, fuzz)
	if err != nil {
		return "", err
	}

	op := snapshot.OpEdit
	if fp.IsCreation() {
		op = snapshot.OpWrite
	}
	if fp.IsDeletion() {
		op = snapshot.OpDelete
	}
	tool.RecordSnapshot(ctx, path, op, beforeBlob, toolName)

	if fp.IsDeletion() {
		return fmt.Sprintf("Deleted %s", path), nil
	}
	if fp.IsCreation() {
		return fmt.Sprintf("Created %s (%d hunk(s) applied)", path, res.HunksApplied), nil
	}
	fuzzNote := ""
	if res.FuzzUsed > 0 {
		fuzzNote = fmt.Sprintf(" (fuzz=%d)", res.FuzzUsed)
	}
	return fmt.Sprintf("Patched %s: %d hunk(s) applied%s", path, res.HunksApplied, fuzzNote), nil
}
