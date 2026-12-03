package mcp

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/logger"
)

// Connect initializes all configured MCP servers.
// Disabled servers are recorded with StatusDisabled.
// Servers that fail to connect are recorded with StatusError.
// Returns the Manager for chaining.
func (m *Manager) Connect(ctx context.Context, servers map[string]config.MCPServerConfig) *Manager {
	for name, cfg := range servers {
		m.connectOne(ctx, name, cfg)
	}
	return m
}

func (m *Manager) connectOne(ctx context.Context, name string, cfg config.MCPServerConfig) {
	op := m.serverOp(name)
	op.Lock()
	defer op.Unlock()

	m.mu.Lock()
	m.configs[name] = cfg
	m.order = append(m.order, name)
	if !cfg.Enabled {
		m.states[name] = &ServerState{Name: name, Status: StatusDisabled}
		m.mu.Unlock()
		return
	}
	m.states[name] = &ServerState{Name: name, Status: StatusConnecting}
	m.mu.Unlock()

	// Error is already logged and recorded in state by dialAndInstall.
	_ = m.dialAndInstall(ctx, name, cfg)
}

type dialResult struct {
	client    Client
	tools     []ToolDef
	resources []ResourceDef
	prompts   []PromptDef
}

// dialAndInstall dials a server and records the result. The caller must hold
// the per-server op mutex and must not hold m.mu.
func (m *Manager) dialAndInstall(ctx context.Context, name string, cfg config.MCPServerConfig) error {
	start := time.Now()
	dr, err := m.dial(ctx, name, cfg)
	durationMs := time.Since(start).Milliseconds()
	if err != nil {
		slog.WarnContext(ctx, logger.EventMCPConnect,
			"server", name, "duration_ms", durationMs, "tools", 0,
			"err", logger.Redact(err.Error()))
		m.mu.Lock()
		m.states[name] = &ServerState{Name: name, Status: StatusError, Error: err}
		m.mu.Unlock()
		return err
	}

	enabledTools := applyToolFilter(cfg, dr.tools)
	m.mu.Lock()
	m.states[name] = &ServerState{
		Name:        name,
		Status:      StatusConnected,
		Client:      dr.client,
		Tools:       dr.tools,
		Resources:   dr.resources,
		Prompts:     dr.prompts,
		ConnectedAt: time.Now(),
	}
	m.registerServerTools(ctx, name, dr.client, enabledTools)
	m.mu.Unlock()
	slog.InfoContext(ctx, logger.EventMCPConnect,
		"server", name, "tools", len(enabledTools), "total", len(dr.tools),
		"duration_ms", durationMs)
	return nil
}

// dial creates a transport client and discovers capabilities. Must not be
// called with m.mu held (HTTP/SSE/stdio handshake is blocking I/O).
func (m *Manager) dial(ctx context.Context, name string, cfg config.MCPServerConfig) (*dialResult, error) {
	var client Client
	var err error

	switch cfg.Type {
	case "local", "stdio", "":
		client, err = NewStdioClient(ctx, cfg.Command, cfg.Environment)
	case "remote", "http":
		if cfg.URL == "" {
			return nil, fmt.Errorf("remote mcp server %q requires a url", name)
		}
		client, err = NewHTTPClient(ctx, cfg.URL, cfg.Headers)
	case "sse":
		if cfg.URL == "" {
			return nil, fmt.Errorf("sse mcp server %q requires a url", name)
		}
		client, err = NewSSEClient(ctx, cfg.URL, cfg.Headers)
	case "streamable-http", "streamable":
		if cfg.URL == "" {
			return nil, fmt.Errorf("streamable http mcp server %q requires a url", name)
		}
		client, err = NewStreamableClient(ctx, cfg.URL, cfg.Headers)
	default:
		return nil, fmt.Errorf("unknown transport type %q for server %q", cfg.Type, name)
	}
	if err != nil {
		return nil, err
	}

	return loadCapabilities(ctx, name, client)
}

// loadCapabilities lists tools (required) and optional resources/prompts.
func loadCapabilities(ctx context.Context, name string, client Client) (*dialResult, error) {
	tools, err := client.ListTools(ctx)
	if err != nil {
		closeServer(ctx, name, client)
		return nil, fmt.Errorf("list tools: %w", err)
	}

	// Optional capabilities: a missing or failed list must not fail connect.
	resources, err := client.ListResources(ctx)
	if err != nil {
		slog.WarnContext(ctx, "mcp list resources failed", "server", name, "err", err)
		resources = nil
	}
	prompts, err := client.ListPrompts(ctx)
	if err != nil {
		slog.WarnContext(ctx, "mcp list prompts failed", "server", name, "err", err)
		prompts = nil
	}

	return &dialResult{
		client:    client,
		tools:     tools,
		resources: resources,
		prompts:   prompts,
	}, nil
}

// unregisterTools removes all tools belonging to serverName from the registry.
func (m *Manager) unregisterTools(serverName string, tools []ToolDef) {
	for _, def := range tools {
		m.registry.Unregister(QualifiedToolName(serverName, def.Name))
	}
}

// registerServerTools registers MCP tools under model-visible qualified names.
func (m *Manager) registerServerTools(ctx context.Context, serverName string, client Client, tools []ToolDef) {
	seen := make(map[string]bool, len(tools))
	for _, def := range tools {
		key := QualifiedToolName(serverName, def.Name)
		if seen[key] {
			slog.WarnContext(ctx, "mcp: skipping duplicate tool name", "server", serverName, "tool", def.Name, "qualified", key)
			continue
		}
		seen[key] = true
		m.registry.Register(NewTool(client, def, serverName))
	}
}
