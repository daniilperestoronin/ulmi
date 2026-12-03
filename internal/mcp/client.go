package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// Client is the MCP session surface that stdio, HTTP, SSE, and streamable
// transports implement. It covers tools, resources, and prompts because every
// current transport and the Manager use the full set. Split into a tools-only
// Caller plus optional Resources/Prompts only when a transport that cannot
// (or must not) advertise those capabilities appears.
type Client interface {
	// ListTools returns the tool definitions advertised by the MCP server.
	ListTools(ctx context.Context) ([]ToolDef, error)

	// Call invokes a named tool with the given JSON-encoded arguments and
	// returns the plain-text result.
	Call(ctx context.Context, name string, args json.RawMessage) (string, error)

	// ListResources returns the resource definitions advertised by the server.
	// Returns nil, nil if the server does not support resources.
	ListResources(ctx context.Context) ([]ResourceDef, error)

	// ReadResource reads a resource by URI.
	ReadResource(ctx context.Context, uri string) ([]ResourceContent, error)

	// ListPrompts returns prompt templates advertised by the server.
	// Returns nil, nil if the server does not support prompts.
	ListPrompts(ctx context.Context) ([]PromptDef, error)

	// GetPrompt renders a prompt template with the given arguments.
	GetPrompt(ctx context.Context, name string, args map[string]string) ([]PromptMessage, error)

	// Close shuts down the underlying connection / subprocess.
	Close(ctx context.Context) error
}

// ── tool.Tool adapter ─────────────────────────────────────────────────────────

// mcpTool wraps a single ToolDef from an MCP server and implements tool.Tool
// so it can be registered in ulmi's tool registry and invoked by the agent.
type mcpTool struct {
	client     Client
	def        ToolDef
	serverName string // for display / logging
}

// NewTool creates a tool.Tool backed by a live MCP Client.
// serverName is used as a prefix in the tool name to avoid collisions between
// tools from different MCP servers.
func NewTool(client Client, def ToolDef, serverName string) tool.Tool {
	return &mcpTool{client: client, def: def, serverName: serverName}
}

// Name implements tool.Tool.
func (t *mcpTool) Name() string {
	return QualifiedToolName(t.serverName, t.def.Name)
}

// Description implements tool.Tool.
func (t *mcpTool) Description() string {
	if t.def.Description == "" {
		return fmt.Sprintf("MCP tool %q from server %q", t.def.Name, t.serverName)
	}
	return fmt.Sprintf("[%s] %s", t.serverName, t.def.Description)
}

// Schema implements tool.Tool.
func (t *mcpTool) Schema() json.RawMessage {
	if len(t.def.InputSchema) > 0 {
		return t.def.InputSchema
	}
	// Return a minimal empty-object schema so the LLM can still call the tool.
	return json.RawMessage(`{"type":"object","properties":{}}`)
}

// Run implements tool.Tool.
func (t *mcpTool) Run(ctx context.Context, params json.RawMessage) (string, error) {
	return t.client.Call(ctx, t.def.Name, params)
}

// ── helpers ───────────────────────────────────────────────────────────────────

// extractText joins the text fields from a toolCallResult into a single string.
func extractText(result toolCallResult) string {
	if result.IsError && len(result.Content) > 0 {
		// Surface error content as a Go error in the caller.
		texts := make([]string, 0, len(result.Content))
		for _, c := range result.Content {
			if c.Type == "text" && c.Text != "" {
				texts = append(texts, c.Text)
			}
		}
		return strings.Join(texts, "\n")
	}
	texts := make([]string, 0, len(result.Content))
	for _, c := range result.Content {
		if c.Type == "text" && c.Text != "" {
			texts = append(texts, c.Text)
		}
	}
	return strings.Join(texts, "\n")
}
