package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestManager_Connect_DisabledServer(t *testing.T) {
	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)

	servers := map[string]config.MCPServerConfig{
		"disabled-srv": {Type: "remote", URL: "http://unused", Enabled: false},
	}
	mgr.Connect(context.Background(), servers)
	defer mgr.Close(t.Context())

	states := mgr.States()
	if len(states) != 1 {
		t.Fatalf("want 1 state, got %d", len(states))
	}
	if states[0].Status != mcp.StatusDisabled {
		t.Errorf("status = %q, want %q", states[0].Status, mcp.StatusDisabled)
	}
	if states[0].Name != "disabled-srv" {
		t.Errorf("name = %q, want %q", states[0].Name, "disabled-srv")
	}
}

func TestManager_Connect_ErrorServer(t *testing.T) {
	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)

	servers := map[string]config.MCPServerConfig{
		"bad-srv": {Type: "remote", URL: "http://127.0.0.1:1", Enabled: true},
	}
	mgr.Connect(context.Background(), servers)
	defer mgr.Close(t.Context())

	states := mgr.States()
	if len(states) != 1 {
		t.Fatalf("want 1 state, got %d", len(states))
	}
	if states[0].Status != mcp.StatusError {
		t.Errorf("status = %q, want %q", states[0].Status, mcp.StatusError)
	}
	if states[0].Error == nil {
		t.Error("expected non-nil error")
	}
}

func TestManager_Connect_FailedLogsDuration(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)
	mgr.Connect(t.Context(), map[string]config.MCPServerConfig{
		"bad-srv": {Type: "remote", URL: "http://127.0.0.1:1", Enabled: true},
	})
	defer mgr.Close(t.Context())

	var saw bool
	for _, line := range bytes.Split(buf.Bytes(), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, line)
		}
		if rec["msg"] != logger.EventMCPConnect {
			continue
		}
		saw = true
		if rec["server"] != "bad-srv" {
			t.Errorf("server = %v", rec["server"])
		}
		if _, ok := rec["duration_ms"].(float64); !ok {
			t.Errorf("duration_ms = %v", rec["duration_ms"])
		}
		if rec["err"] == nil || rec["err"] == "" {
			t.Error("expected err field")
		}
	}
	if !saw {
		t.Fatalf("missing connect failed log: %s", buf.String())
	}
}

func TestManager_States_ReturnsAll(t *testing.T) {
	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)

	servers := map[string]config.MCPServerConfig{
		"srv-a": {Type: "remote", URL: "http://127.0.0.1:1", Enabled: true},
		"srv-b": {Type: "remote", URL: "http://127.0.0.1:2", Enabled: false},
	}
	mgr.Connect(context.Background(), servers)
	defer mgr.Close(t.Context())

	states := mgr.States()
	if len(states) != 2 {
		t.Fatalf("want 2 states, got %d", len(states))
	}
}

func TestManager_State_SingleServer(t *testing.T) {
	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)

	servers := map[string]config.MCPServerConfig{
		"my-srv": {Type: "remote", URL: "http://127.0.0.1:1", Enabled: false},
	}
	mgr.Connect(context.Background(), servers)
	defer mgr.Close(t.Context())

	s := mgr.State("my-srv")
	if s == nil {
		t.Fatal("expected non-nil state")
		return
	}
	if s.Status != mcp.StatusDisabled {
		t.Errorf("status = %q, want %q", s.Status, mcp.StatusDisabled)
	}

	missing := mgr.State("nonexistent")
	if missing != nil {
		t.Error("expected nil for nonexistent server")
	}
}

func TestManager_Disable(t *testing.T) {
	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)

	servers := map[string]config.MCPServerConfig{
		"fail-srv": {Type: "remote", URL: "http://127.0.0.1:1", Enabled: true},
	}
	mgr.Connect(context.Background(), servers)
	defer mgr.Close(t.Context())

	err := mgr.Disable(t.Context(), "fail-srv")
	if err != nil {
		t.Fatalf("Disable: %v", err)
	}
	s := mgr.State("fail-srv")
	if s.Status != mcp.StatusDisabled {
		t.Errorf("status after disable = %q, want %q", s.Status, mcp.StatusDisabled)
	}
}

func TestManager_Disable_NotConfigured(t *testing.T) {
	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)
	mgr.Connect(context.Background(), nil)

	err := mgr.Disable(t.Context(), "ghost")
	if err == nil {
		t.Error("expected error for unconfigured server")
	}
}

func TestManager_Reconnect_NotConfigured(t *testing.T) {
	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)
	mgr.Connect(context.Background(), nil)

	err := mgr.Reconnect(context.Background(), "ghost")
	if err == nil {
		t.Error("expected error for unconfigured server")
	}
}

func TestManager_Disconnect(t *testing.T) {
	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)

	servers := map[string]config.MCPServerConfig{
		"srv": {Type: "remote", URL: "http://127.0.0.1:1", Enabled: true},
	}
	mgr.Connect(context.Background(), servers)
	defer mgr.Close(t.Context())

	err := mgr.Disconnect(t.Context(), "srv")
	if err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	s := mgr.State("srv")
	if s.Status != mcp.StatusDisconnected {
		t.Errorf("status = %q, want %q", s.Status, mcp.StatusDisconnected)
	}
}

func TestManager_ToggleTool_NotConfigured(t *testing.T) {
	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)
	mgr.Connect(context.Background(), nil)

	_, err := mgr.ToggleTool(t.Context(), "ghost", "tool")
	if err == nil {
		t.Error("expected error for unconfigured server")
	}
}

func TestManager_ToggleTool_ToolNotFound(t *testing.T) {
	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)

	servers := map[string]config.MCPServerConfig{
		"srv": {Type: "remote", URL: "http://127.0.0.1:1", Enabled: false},
	}
	mgr.Connect(context.Background(), servers)
	defer mgr.Close(t.Context())

	_, err := mgr.ToggleTool(t.Context(), "srv", "nonexistent")
	if err == nil {
		t.Error("expected error for nonexistent tool")
	}
}
