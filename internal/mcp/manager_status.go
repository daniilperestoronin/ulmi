package mcp

import (
	"context"
	"fmt"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

// States returns a snapshot of all server states in config order.
func (m *Manager) States() []ServerState {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]ServerState, 0, len(m.order))
	for _, name := range m.order {
		if s, ok := m.states[name]; ok {
			out = append(out, *s)
		}
	}
	return out
}

// State returns the state for a single server, or nil if not found.
func (m *Manager) State(name string) *ServerState {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s, ok := m.states[name]
	if !ok {
		return nil
	}
	cp := *s
	return &cp
}

// Configs returns the stored configs map (for config persistence operations).
func (m *Manager) Configs() map[string]config.MCPServerConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]config.MCPServerConfig, len(m.configs))
	for k, v := range m.configs {
		out[k] = v
	}
	return out
}

// Reconnect disconnects (if connected) and re-establishes a connection
// to the named server. Returns an error if the server is not configured
// or if the connection attempt fails.
func (m *Manager) Reconnect(ctx context.Context, name string) error {
	op := m.serverOp(name)
	op.Lock()
	defer op.Unlock()

	m.mu.Lock()
	cfg, ok := m.configs[name]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("server %q not configured", name)
	}
	state, ok := m.states[name]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("server %q has no state", name)
	}
	old := state.Client
	if old != nil {
		m.unregisterTools(name, state.Tools)
	}
	m.states[name] = &ServerState{Name: name, Status: StatusConnecting}
	m.mu.Unlock()

	if old != nil {
		closeServer(ctx, name, old)
	}
	return m.dialAndInstall(ctx, name, cfg)
}

// Disconnect closes the connection to the named server without removing
// it from configuration. The server transitions to StatusDisconnected.
func (m *Manager) Disconnect(ctx context.Context, name string) error {
	op := m.serverOp(name)
	op.Lock()
	defer op.Unlock()

	m.mu.Lock()
	state, ok := m.states[name]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("server %q not configured", name)
	}
	client := state.Client
	if client != nil {
		m.unregisterTools(name, state.Tools)
	}
	m.states[name] = &ServerState{Name: name, Status: StatusDisconnected}
	m.mu.Unlock()

	if client != nil {
		closeServer(ctx, name, client)
	}
	return nil
}

// Enable marks the named server enabled and reconnects it.
func (m *Manager) Enable(ctx context.Context, name string) error {
	m.mu.Lock()
	cfg, ok := m.configs[name]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("server %q not configured", name)
	}
	cfg.Enabled = true
	m.configs[name] = cfg
	m.mu.Unlock()

	return m.Reconnect(ctx, name)
}

// Disable disconnects the server and marks it as disabled.
func (m *Manager) Disable(ctx context.Context, name string) error {
	op := m.serverOp(name)
	op.Lock()
	defer op.Unlock()

	m.mu.Lock()
	state, ok := m.states[name]
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("server %q not configured", name)
	}
	client := state.Client
	if client != nil {
		m.unregisterTools(name, state.Tools)
	}
	cfg := m.configs[name]
	cfg.Enabled = false
	m.configs[name] = cfg
	m.states[name] = &ServerState{Name: name, Status: StatusDisabled}
	m.mu.Unlock()

	if client != nil {
		closeServer(ctx, name, client)
	}
	return nil
}

// IsToolEnabled reports whether a tool is currently registered in the registry.
func (m *Manager) IsToolEnabled(serverName, toolName string) bool {
	qualifiedName := QualifiedToolName(serverName, toolName)
	_, exists := m.registry.Get(qualifiedName)
	return exists
}
