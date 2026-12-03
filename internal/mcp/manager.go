package mcp

import (
	"context"
	"log/slog"
	"sync"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// Manager owns the lifecycle of all MCP server connections.
// It tracks every configured server (including disabled and failed ones)
// and supports runtime operations: reconnect, disconnect, enable, disable.
type Manager struct {
	mu       sync.RWMutex
	opMu     map[string]*sync.Mutex // per-server connect/disconnect; lock before mu
	states   map[string]*ServerState
	configs  map[string]config.MCPServerConfig
	order    []string // preserves config iteration order
	registry *tool.Registry
	cfgPath  string // path to ulmi.yaml for persisting changes
}

// NewManager creates a Manager bound to the given tool registry.
// The registry is used for dynamic tool registration/unregistration
// when servers connect or are toggled.
func NewManager(reg *tool.Registry) *Manager {
	return &Manager{
		states:   make(map[string]*ServerState),
		configs:  make(map[string]config.MCPServerConfig),
		opMu:     make(map[string]*sync.Mutex),
		registry: reg,
	}
}

func (m *Manager) serverOp(name string) *sync.Mutex {
	m.mu.Lock()
	defer m.mu.Unlock()
	lk, ok := m.opMu[name]
	if !ok {
		lk = &sync.Mutex{}
		m.opMu[name] = lk
	}
	return lk
}

// Close shuts down all active server connections.
func (m *Manager) Close(ctx context.Context) {
	m.mu.Lock()
	names := make([]string, 0, len(m.states))
	seen := make(map[string]bool, len(m.states))
	for _, name := range m.order {
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	for name := range m.states {
		if !seen[name] {
			names = append(names, name)
		}
	}
	m.mu.Unlock()

	for _, name := range names {
		op := m.serverOp(name)
		op.Lock()
		m.mu.Lock()
		state := m.states[name]
		var client Client
		if state != nil {
			client = state.Client
		}
		delete(m.states, name)
		m.mu.Unlock()
		if client != nil {
			closeServer(ctx, name, client)
		}
		op.Unlock()
	}

	m.mu.Lock()
	m.states = make(map[string]*ServerState)
	m.mu.Unlock()
}

// closeServer closes an MCP client and logs a Close error the same way
// Manager.Close does. The original operation's error is not replaced.
func closeServer(ctx context.Context, name string, client Client) {
	if client == nil {
		return
	}
	if err := client.Close(ctx); err != nil {
		slog.WarnContext(ctx, "mcp server close failed", "server", name, "err", err)
	}
}
