// Package mcp implements a client for the Model Context Protocol (MCP).
//
// MCP is a standardised JSON-RPC 2.0 protocol that lets AI models communicate
// with external tool servers.  This package provides two transport
// implementations (stdio and HTTP/SSE) and a Manager that orchestrates the
// lifecycle of multiple servers configured in ulmi.yaml.
//
// Reference: https://modelcontextprotocol.io/specification
package mcp

import (
	"encoding/json"
	"fmt"
)

// ── JSON-RPC 2.0 wire types ───────────────────────────────────────────────────

const jsonrpcVersion = "2.0"

// Request is a JSON-RPC 2.0 request message.
type Request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"` // JSON-RPC id is number, string, or null
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Response is a JSON-RPC 2.0 response message.
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// RPCError is a JSON-RPC 2.0 error object.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// Error implements the error interface.
func (e *RPCError) Error() string {
	return fmt.Sprintf("mcp rpc error %d: %s", e.Code, e.Message)
}

// newRequest creates a numbered request object with the given params.
func newRequest(id int, method string, params any) (*Request, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	return &Request{
		JSONRPC: jsonrpcVersion,
		ID:      id,
		Method:  method,
		Params:  raw,
	}, nil
}

// newInitializedNotification creates the MCP "notifications/initialized" JSON-RPC notification.
func newInitializedNotification(params any) (*Request, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	return &Request{
		JSONRPC: jsonrpcVersion,
		Method:  "notifications/initialized",
		Params:  raw,
	}, nil
}

// ── MCP protocol messages ─────────────────────────────────────────────────────

// clientInfo is sent in the initialize request.
type clientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// initializeParams is the payload for the "initialize" method.
type initializeParams struct {
	ProtocolVersion string         `json:"protocolVersion"`
	Capabilities    map[string]any `json:"capabilities"`
	ClientInfo      clientInfo     `json:"clientInfo"`
}

// ToolDef describes a single tool exposed by an MCP server.
type ToolDef struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

// toolsListResult is the response body for "tools/list".
type toolsListResult struct {
	Tools []ToolDef `json:"tools"`
}

func toolsOrEmpty(tools []ToolDef) []ToolDef {
	if tools == nil {
		return []ToolDef{}
	}
	return tools
}

// toolCallParams is the payload for "tools/call".
type toolCallParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
}

// contentItem is a single item in a "tools/call" response.
type contentItem struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// toolCallResult is the response body for "tools/call".
type toolCallResult struct {
	Content []contentItem `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

// ── MCP resources ────────────────────────────────────────────────────────────

// ResourceDef describes a resource advertised by an MCP server.
type ResourceDef struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	MimeType    string `json:"mimeType,omitempty"`
}

// resourcesListResult is the response body for "resources/list".
type resourcesListResult struct {
	Resources []ResourceDef `json:"resources"`
}

// resourceReadParams is the payload for "resources/read".
type resourceReadParams struct {
	URI string `json:"uri"`
}

// ResourceContent is a single content block from "resources/read".
type ResourceContent struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text,omitempty"`
	Blob     string `json:"blob,omitempty"` // base64-encoded binary
}

// resourceReadResult is the response body for "resources/read".
type resourceReadResult struct {
	Contents []ResourceContent `json:"contents"`
}

// ── MCP prompts ──────────────────────────────────────────────────────────────

// PromptArgument describes a parameter for a prompt template.
type PromptArgument struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

// PromptDef describes a prompt template exposed by an MCP server.
type PromptDef struct {
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	Arguments   []PromptArgument `json:"arguments,omitempty"`
}

// promptsListResult is the response body for "prompts/list".
type promptsListResult struct {
	Prompts []PromptDef `json:"prompts"`
}

// promptGetParams is the payload for "prompts/get".
type promptGetParams struct {
	Name      string            `json:"name"`
	Arguments map[string]string `json:"arguments,omitempty"`
}

// PromptMessage is a single message from a "prompts/get" response.
type PromptMessage struct {
	Role    string      `json:"role"`
	Content ContentPart `json:"content"`
}

// ContentPart represents a content part in a prompt message.
type ContentPart struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// promptGetResult is the response body for "prompts/get".
type promptGetResult struct {
	Description string          `json:"description,omitempty"`
	Messages    []PromptMessage `json:"messages"`
}
