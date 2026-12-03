package permission

import (
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

const (
	mcpToolNamePrefix    = "mcp"
	mcpToolNameDelimiter = "__"
)

// SetMCP attaches per-server MCP tool permission maps used during Evaluate.
// Keys in each server's Permissions map are short tool names (or "*").
func (e *Evaluator) SetMCP(servers map[string]config.MCPServerConfig) {
	if e == nil {
		return
	}
	e.mcp = servers
}

// mcpLevelFor resolves allow|ask|deny for a qualified MCP tool name from
// mcp.<server>.permissions. Explicit tool keys win over "*".
func mcpLevelFor(toolName string, servers map[string]config.MCPServerConfig) string {
	if len(servers) == 0 {
		return ""
	}
	server, tool, ok := splitQualifiedToolName(toolName)
	if !ok {
		return ""
	}
	cfg, ok := servers[server]
	if !ok || len(cfg.Permissions) == 0 {
		return ""
	}
	if ls := strings.TrimSpace(cfg.Permissions[tool]); ls != "" {
		return ls
	}
	return strings.TrimSpace(cfg.Permissions["*"])
}

// splitQualifiedToolName parses mcp__server__tool. Duplicated from
// mcp.SplitQualifiedToolName so this policy package does not import the
// protocol package. Keep the two parsers in lockstep.
func splitQualifiedToolName(qualified string) (serverName, toolName string, ok bool) {
	prefix := mcpToolNamePrefix + mcpToolNameDelimiter
	if !strings.HasPrefix(qualified, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(qualified, prefix)
	idx := strings.Index(rest, mcpToolNameDelimiter)
	if idx <= 0 {
		return "", "", false
	}
	serverName = rest[:idx]
	toolName = rest[idx+len(mcpToolNameDelimiter):]
	if toolName == "" {
		return "", "", false
	}
	return serverName, toolName, true
}
