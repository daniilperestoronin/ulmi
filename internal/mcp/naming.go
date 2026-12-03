package mcp

import (
	"crypto/sha1" //nolint:gosec // G505: non-cryptographic fingerprint for truncated MCP tool names
	"fmt"
	"strings"
)

const (
	mcpToolNamePrefix    = "mcp"
	mcpToolNameDelimiter = "__"
	maxToolNameLength    = 64
)

// QualifiedToolName returns the model-visible name for an MCP tool.
// It follows the Codex/Claude Code convention: mcp__{server}__{tool},
// sanitized for provider APIs that require ^[a-zA-Z0-9_-]+$.
func QualifiedToolName(serverName, toolName string) string {
	raw := qualifiedToolNameRaw(serverName, toolName)
	name := sanitizeResponsesAPIToolName(raw)
	if len(name) > maxToolNameLength {
		hash := sha1Hex(raw)
		prefixLen := maxToolNameLength - len(hash)
		if prefixLen < 1 {
			return hash[:maxToolNameLength]
		}
		name = name[:prefixLen] + hash
	}
	return name
}

func qualifiedToolNameRaw(serverName, toolName string) string {
	return mcpToolNamePrefix +
		mcpToolNameDelimiter +
		serverName +
		mcpToolNameDelimiter +
		toolName
}

// sanitizeResponsesAPIToolName replaces characters outside [a-zA-Z0-9_-] with '_'.
func sanitizeResponsesAPIToolName(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		if (r >= 'a' && r <= 'z') ||
			(r >= 'A' && r <= 'Z') ||
			(r >= '0' && r <= '9') ||
			r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "_"
	}
	return b.String()
}

func sha1Hex(s string) string {
	sum := sha1.Sum([]byte(s)) //nolint:gosec // G401: name fingerprint, not a security hash
	return fmt.Sprintf("%x", sum)
}

// SplitQualifiedToolName parses a model-visible MCP tool name into server and tool.
// It returns ok=false for names that were truncated or do not follow the mcp__ prefix.
func SplitQualifiedToolName(qualified string) (serverName, toolName string, ok bool) {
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
