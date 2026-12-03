// Package lsp (tools.go) exposes LSP capabilities as tool.Tool implementations
// that the agent can invoke at runtime.
//
// All tools share a single *Manager injected at construction time.  When the
// manager has not been initialised yet, the first tool call triggers the LSP
// handshake transparently.
//
// Tool naming follows the pattern "lsp_<operation>" so the agent can easily
// identify them as LSP-backed capabilities.
package lsp

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// Tools returns a slice of tool.Tool implementations backed by mgr.
// Register them in the tool registry to expose LSP capabilities to the agent.
func Tools(mgr *Manager) []tool.Tool {
	return []tool.Tool{
		&definitionTool{mgr: mgr},
		&referencesTool{mgr: mgr},
		&hoverTool{mgr: mgr},
		&symbolsTool{mgr: mgr},
		&callHierarchyTool{mgr: mgr},
	}
}

// ── Shared parameter types ────────────────────────────────────────────────────

// posParams is the common input for position-based tools.
type posParams struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

const posSchema = `{
	"type": "object",
	"properties": {
		"file":   {"type":"string","description":"Absolute or relative path to the source file."},
		"line":   {"type":"integer","description":"Zero-based line number."},
		"column": {"type":"integer","description":"Zero-based character offset on the line."}
	},
	"required": ["file","line","column"]
}`

// ── lsp_definition ────────────────────────────────────────────────────────────

type definitionTool struct{ mgr *Manager }

// Name implements tool.Tool.
func (t *definitionTool) Name() string { return "lsp_definition" }

// Schema implements tool.Tool.
func (t *definitionTool) Schema() json.RawMessage { return json.RawMessage(posSchema) }

// Description implements tool.Tool.
func (t *definitionTool) Description() string {
	return "[LSP] Find the definition(s) of the symbol at the given file position. " +
		"Returns a list of file:line locations."
}

// Run implements tool.Tool.
func (t *definitionTool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	var p posParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("lsp_definition: invalid params: %w", err)
	}
	locs, err := t.mgr.Definition(ctx, p.File, p.Line, p.Column)
	if err != nil {
		return "", fmt.Errorf("lsp_definition: %w", err)
	}
	return formatLocations(locs), nil
}

// ── lsp_references ────────────────────────────────────────────────────────────

type referencesTool struct{ mgr *Manager }

// Name implements tool.Tool.
func (t *referencesTool) Name() string { return "lsp_references" }

// Schema implements tool.Tool.
func (t *referencesTool) Schema() json.RawMessage { return json.RawMessage(posSchema) }

// Description implements tool.Tool.
func (t *referencesTool) Description() string {
	return "[LSP] Find all references to the symbol at the given file position. " +
		"Returns a list of file:line locations where the symbol is used."
}

// Run implements tool.Tool.
func (t *referencesTool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	var p posParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("lsp_references: invalid params: %w", err)
	}
	locs, err := t.mgr.References(ctx, p.File, p.Line, p.Column)
	if err != nil {
		return "", fmt.Errorf("lsp_references: %w", err)
	}
	if len(locs) == 0 {
		return "(no references found)", nil
	}
	return fmt.Sprintf("Found %d reference(s):\n%s", len(locs), formatLocations(locs)), nil
}

// ── lsp_hover ─────────────────────────────────────────────────────────────────

type hoverTool struct{ mgr *Manager }

// Name implements tool.Tool.
func (t *hoverTool) Name() string { return "lsp_hover" }

// Schema implements tool.Tool.
func (t *hoverTool) Schema() json.RawMessage { return json.RawMessage(posSchema) }

// Description implements tool.Tool.
func (t *hoverTool) Description() string {
	return "[LSP] Get hover documentation (type signature, docstring) for the symbol " +
		"at the given file position."
}

// Run implements tool.Tool.
func (t *hoverTool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	var p posParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("lsp_hover: invalid params: %w", err)
	}
	text, err := t.mgr.Hover(ctx, p.File, p.Line, p.Column)
	if err != nil {
		return "", fmt.Errorf("lsp_hover: %w", err)
	}
	return text, nil
}

// ── lsp_symbols ───────────────────────────────────────────────────────────────

type symbolsTool struct{ mgr *Manager }

// Name implements tool.Tool.
func (t *symbolsTool) Name() string { return "lsp_symbols" }

// Schema implements tool.Tool.
func (t *symbolsTool) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"query": {
				"type": "string",
				"description": "Search string for workspace symbols. Use empty string to list all."
			}
		},
		"required": ["query"]
	}`)
}

// Description implements tool.Tool.
func (t *symbolsTool) Description() string {
	return "[LSP] Search the entire workspace for symbols matching query. " +
		"Returns name, kind, and location for each match."
}

// Run implements tool.Tool.
func (t *symbolsTool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	var p struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("lsp_symbols: invalid params: %w", err)
	}
	syms, err := t.mgr.Symbols(ctx, p.Query)
	if err != nil {
		return "", fmt.Errorf("lsp_symbols: %w", err)
	}
	return formatSymbols(syms), nil
}

// ── lsp_call_hierarchy ────────────────────────────────────────────────────────

type callHierarchyTool struct{ mgr *Manager }

// Name implements tool.Tool.
func (t *callHierarchyTool) Name() string { return "lsp_call_hierarchy" }

// Schema implements tool.Tool.
func (t *callHierarchyTool) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"file":      {"type":"string","description":"Absolute or relative path to the source file."},
			"line":      {"type":"integer","description":"Zero-based line number."},
			"column":    {"type":"integer","description":"Zero-based character offset on the line."},
			"direction": {"type":"string","enum":["incoming","outgoing"],"description":"'incoming' for callers, 'outgoing' for callees."}
		},
		"required": ["file","line","column","direction"]
	}`)
}

// Description implements tool.Tool.
func (t *callHierarchyTool) Description() string {
	return "[LSP] Retrieve the call hierarchy for the function at the given position. " +
		"direction='incoming' returns callers; direction='outgoing' returns callees."
}

// Run implements tool.Tool.
func (t *callHierarchyTool) Run(ctx context.Context, raw json.RawMessage) (string, error) {
	var p struct {
		File      string `json:"file"`
		Line      int    `json:"line"`
		Column    int    `json:"column"`
		Direction string `json:"direction"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("lsp_call_hierarchy: invalid params: %w", err)
	}
	if p.Direction != "incoming" && p.Direction != "outgoing" {
		return "", fmt.Errorf("lsp_call_hierarchy: direction must be 'incoming' or 'outgoing'")
	}

	items, err := t.mgr.CallHierarchyPrepare(ctx, p.File, p.Line, p.Column)
	if err != nil {
		return "", fmt.Errorf("lsp_call_hierarchy prepare: %w", err)
	}
	if len(items) == 0 {
		return "(no call hierarchy item found at this position)", nil
	}

	var sb strings.Builder
	for _, item := range items {
		switch p.Direction {
		case "incoming":
			calls, err := t.mgr.IncomingCalls(ctx, item)
			if err != nil {
				return "", fmt.Errorf("lsp_call_hierarchy incomingCalls: %w", err)
			}
			if len(calls) == 0 {
				fmt.Fprintf(&sb, "%s: no callers found\n", item.Name)
				continue
			}
			fmt.Fprintf(&sb, "Callers of %s (%d):\n", item.Name, len(calls))
			for _, c := range calls {
				fmt.Fprintf(&sb, "  %s  %s:%d\n",
					c.From.Name, fileURIToPath(c.From.URI), c.From.Range.Start.Line+1)
			}
		case "outgoing":
			calls, err := t.mgr.OutgoingCalls(ctx, item)
			if err != nil {
				return "", fmt.Errorf("lsp_call_hierarchy outgoingCalls: %w", err)
			}
			if len(calls) == 0 {
				fmt.Fprintf(&sb, "%s: no callees found\n", item.Name)
				continue
			}
			fmt.Fprintf(&sb, "Callees of %s (%d):\n", item.Name, len(calls))
			for _, c := range calls {
				fmt.Fprintf(&sb, "  %s  %s:%d\n",
					c.To.Name, fileURIToPath(c.To.URI), c.To.Range.Start.Line+1)
			}
		}
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// ── Formatting helpers ────────────────────────────────────────────────────────

func formatLocations(locs []Location) string {
	if len(locs) == 0 {
		return "(no locations found)"
	}
	var sb strings.Builder
	for _, loc := range locs {
		path := fileURIToPath(loc.URI)
		// Show relative path when possible.
		if rel, err := filepath.Rel(".", path); err == nil {
			path = rel
		}
		fmt.Fprintf(&sb, "%s:%d:%d\n",
			path, loc.Range.Start.Line+1, loc.Range.Start.Character+1)
	}
	return strings.TrimRight(sb.String(), "\n")
}

func formatSymbols(syms []SymbolInformation) string {
	if len(syms) == 0 {
		return "(no symbols found)"
	}
	var sb strings.Builder
	for _, s := range syms {
		path := fileURIToPath(s.Location.URI)
		if rel, err := filepath.Rel(".", path); err == nil {
			path = rel
		}
		container := ""
		if s.ContainerName != "" {
			container = s.ContainerName + "."
		}
		fmt.Fprintf(&sb, "%-12s %s%s  %s:%d\n",
			s.Kind.String(), container, s.Name,
			path, s.Location.Range.Start.Line+1)
	}
	return strings.TrimRight(sb.String(), "\n")
}
