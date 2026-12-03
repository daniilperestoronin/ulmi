package proj

import (
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// MCPServerStatuses maps engine states to status-panel rows.
func MCPServerStatuses(states []mcp.ServerState) []status.MCPServerStatus {
	if len(states) == 0 {
		return nil
	}
	out := make([]status.MCPServerStatus, 0, len(states))
	for _, s := range states {
		out = append(out, status.MCPServerStatus{
			Name:   s.Name,
			Status: string(s.Status),
		})
	}
	return out
}

// DisabledMCPTools reports server:tool keys blocked by allow/block lists.
func DisabledMCPTools(configs map[string]config.MCPServerConfig, states []mcp.ServerState) map[string]bool {
	disabled := make(map[string]bool)
	for _, st := range states {
		cfg, ok := configs[st.Name]
		if !ok {
			continue
		}
		for _, t := range st.Tools {
			if !MCPToolAllowed(cfg, t.Name) {
				disabled[st.Name+":"+t.Name] = true
			}
		}
	}
	return disabled
}

// MCPToolAllowed reports whether toolName is permitted by the server config.
func MCPToolAllowed(cfg config.MCPServerConfig, toolName string) bool {
	if len(cfg.AllowTools) > 0 {
		for _, name := range cfg.AllowTools {
			if name == toolName {
				return true
			}
		}
		return false
	}
	if len(cfg.BlockTools) > 0 {
		for _, name := range cfg.BlockTools {
			if name == toolName {
				return false
			}
		}
	}
	return true
}

// MCPCounts is connected/total from a manager (nil-safe).
func MCPCounts(mgr *mcp.Manager) (total, connected int) {
	if mgr == nil {
		return 0, 0
	}
	return CountConnectedMCP(mgr.States())
}

// MCPStatusesFrom is status-panel rows from a manager (nil-safe).
func MCPStatusesFrom(mgr *mcp.Manager) []status.MCPServerStatus {
	if mgr == nil {
		return nil
	}
	return MCPServerStatuses(mgr.States())
}

// DisabledToolsFrom is blocked server:tool keys from a manager (nil-safe).
func DisabledToolsFrom(mgr *mcp.Manager, states []mcp.ServerState) map[string]bool {
	if mgr == nil {
		return nil
	}
	return DisabledMCPTools(mgr.Configs(), states)
}

// CountConnectedMCP returns total servers and how many are connected.
func CountConnectedMCP(states []mcp.ServerState) (total, connected int) {
	total = len(states)
	for _, s := range states {
		if s.Status == mcp.StatusConnected {
			connected++
		}
	}
	return total, connected
}

// MCPActionNotice is the chat line after reconnect/enable/disable.
func MCPActionNotice(action, server string, err error) string {
	if err != nil {
		return "⚠  MCP " + action + " \"" + server + "\": " + err.Error()
	}
	return "✓ MCP " + action + " \"" + server + "\": success"
}

// MCPToggleNotice is the chat line after toggling a server tool.
func MCPToggleNotice(server, toolName string, enabled bool, err error) string {
	if err != nil {
		return "⚠  MCP tool toggle: " + err.Error()
	}
	state := "enabled"
	if !enabled {
		state = "disabled"
	}
	return "✓ Tool " + server + ":" + toolName + " " + state
}
