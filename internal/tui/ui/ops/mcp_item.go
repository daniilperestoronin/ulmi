package ops

import "time"

// MCP connection statuses. Values match the engine strings so App can copy
// mcp.ServerStatus without a views→mcp import.
const (
	MCPConnected    = "connected"
	MCPDisconnected = "disconnected"
	MCPError        = "error"
	MCPDisabled     = "disabled"
	MCPConnecting   = "connecting"
)

// MCPToolItem is one tool advertised by an MCP server.
type MCPToolItem struct {
	Name        string
	Description string
}

// MCPServerItem is the views projection of an MCP server runtime state.
type MCPServerItem struct {
	Name          string
	Status        string
	Error         string
	ConnectedAt   time.Time
	Tools         []MCPToolItem
	ResourceCount int
	PromptCount   int
}
