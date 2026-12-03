package mcp

import "time"

// ServerStatus represents the connection state of an MCP server.
type ServerStatus string

// MCP server connection states.
const (
	StatusConnected    ServerStatus = "connected"
	StatusDisconnected ServerStatus = "disconnected"
	StatusError        ServerStatus = "error"
	StatusDisabled     ServerStatus = "disabled"
	StatusConnecting   ServerStatus = "connecting"
)

// ServerState holds the full runtime state of one MCP server.
type ServerState struct {
	Name        string
	Status      ServerStatus
	Error       error
	Client      Client
	Tools       []ToolDef
	Resources   []ResourceDef
	Prompts     []PromptDef
	ConnectedAt time.Time
}
