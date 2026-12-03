package mcp

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

// SetConfigPath sets the path to ulmi.yaml for persisting runtime changes.
func (m *Manager) SetConfigPath(path string) {
	m.cfgPath = path
}

// ToggleTool registers or unregisters a single tool from the registry
// and persists the change to the server's config (AllowTools/BlockTools).
// Returns true if the tool is now enabled, false if disabled.
func (m *Manager) ToggleTool(ctx context.Context, serverName, toolName string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	state, ok := m.states[serverName]
	if !ok {
		return false, fmt.Errorf("server %q not configured", serverName)
	}

	var toolDef *ToolDef
	for i := range state.Tools {
		if state.Tools[i].Name == toolName {
			toolDef = &state.Tools[i]
			break
		}
	}
	if toolDef == nil {
		return false, fmt.Errorf("tool %q not found on server %q", toolName, serverName)
	}

	qualifiedName := QualifiedToolName(serverName, toolName)
	var nowEnabled bool
	if _, exists := m.registry.Get(qualifiedName); exists {
		m.registry.Unregister(qualifiedName)
		nowEnabled = false
	} else {
		if state.Client != nil {
			m.registerServerTools(ctx, serverName, state.Client, []ToolDef{*toolDef})
		}
		nowEnabled = true
	}

	cfg := m.configs[serverName]
	m.updateToolFilterConfig(&cfg, toolName, nowEnabled)
	m.configs[serverName] = cfg

	if m.cfgPath != "" {
		if err := config.UpdateMCPServer(m.cfgPath, serverName, cfg); err != nil {
			slog.WarnContext(ctx, "failed to persist tool toggle", "server", serverName, "tool", toolName, "err", err)
		}
	}

	return nowEnabled, nil
}

// updateToolFilterConfig adjusts AllowTools/BlockTools for a tool toggle.
func (m *Manager) updateToolFilterConfig(cfg *config.MCPServerConfig, toolName string, enabled bool) {
	if len(cfg.AllowTools) > 0 {
		if enabled {
			cfg.AllowTools = appendUnique(cfg.AllowTools, toolName)
		} else {
			cfg.AllowTools = removeFromSlice(cfg.AllowTools, toolName)
		}
		return
	}

	// Using BlockTools mode (or default).
	if enabled {
		cfg.BlockTools = removeFromSlice(cfg.BlockTools, toolName)
	} else {
		cfg.BlockTools = appendUnique(cfg.BlockTools, toolName)
	}
}

// UpdateConfig replaces the stored config for a server (used after persisting changes).
func (m *Manager) UpdateConfig(name string, cfg config.MCPServerConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.configs[name] = cfg
}

// applyToolFilter returns the subset of tools that should be registered
// based on the server's AllowTools/BlockTools config.
func applyToolFilter(cfg config.MCPServerConfig, tools []ToolDef) []ToolDef {
	if len(cfg.AllowTools) > 0 {
		allowed := make(map[string]bool, len(cfg.AllowTools))
		for _, name := range cfg.AllowTools {
			allowed[name] = true
		}
		out := make([]ToolDef, 0, len(cfg.AllowTools))
		for _, t := range tools {
			if allowed[t.Name] {
				out = append(out, t)
			}
		}
		return out
	}
	if len(cfg.BlockTools) > 0 {
		blocked := make(map[string]bool, len(cfg.BlockTools))
		for _, name := range cfg.BlockTools {
			blocked[name] = true
		}
		out := make([]ToolDef, 0, len(tools))
		for _, t := range tools {
			if !blocked[t.Name] {
				out = append(out, t)
			}
		}
		return out
	}
	return tools
}

func appendUnique(slice []string, item string) []string {
	for _, s := range slice {
		if s == item {
			return slice
		}
	}
	return append(slice, item)
}

func removeFromSlice(slice []string, item string) []string {
	out := make([]string, 0, len(slice))
	for _, s := range slice {
		if s != item {
			out = append(out, s)
		}
	}
	return out
}
