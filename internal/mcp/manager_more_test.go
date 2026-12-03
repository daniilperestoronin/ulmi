package mcp_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestManager_Enable_ReconnectsDisabledServer(t *testing.T) {
	srv := newStreamableTestServer()
	t.Cleanup(srv.Close)

	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)
	mgr.Connect(t.Context(), map[string]config.MCPServerConfig{
		"s": {Type: "streamable-http", URL: srv.URL(), Enabled: false},
	})
	t.Cleanup(func() { mgr.Close(t.Context()) })
	if got := mgr.State("s"); got == nil || got.Status != mcp.StatusDisabled {
		t.Fatalf("status = %+v, want disabled", got)
	}
	if err := mgr.Enable(t.Context(), "s"); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if got := mgr.State("s"); got == nil || got.Status != mcp.StatusConnected {
		t.Fatalf("status after Enable = %+v, want connected", got)
	}
}

func TestManager_Reconnect_AfterDisconnect(t *testing.T) {
	srv := newStreamableTestServer()
	t.Cleanup(srv.Close)

	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)
	mgr.Connect(t.Context(), map[string]config.MCPServerConfig{
		"s": {Type: "streamable-http", URL: srv.URL(), Enabled: true},
	})
	t.Cleanup(func() { mgr.Close(t.Context()) })
	if err := mgr.Disconnect(t.Context(), "s"); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if err := mgr.Reconnect(t.Context(), "s"); err != nil {
		t.Fatalf("Reconnect: %v", err)
	}
	if got := mgr.State("s"); got == nil || got.Status != mcp.StatusConnected {
		t.Fatalf("status after Reconnect = %+v, want connected", got)
	}
}

func TestManager_Connect_LogsMCPConnectOnSuccess(t *testing.T) {
	srv := newStreamableTestServer()
	t.Cleanup(srv.Close)

	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)
	mgr.Connect(t.Context(), map[string]config.MCPServerConfig{
		"s": {Type: "streamable-http", URL: srv.URL(), Enabled: true},
	})
	t.Cleanup(func() { mgr.Close(t.Context()) })

	var rec map[string]any
	for _, line := range bytes.Split(buf.Bytes(), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var row map[string]any
		if err := json.Unmarshal(line, &row); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if row["msg"] == logger.EventMCPConnect && rec == nil {
			rec = row
		}
	}
	if rec == nil {
		t.Fatalf("missing %s: %s", logger.EventMCPConnect, buf.String())
	}
	if rec["server"] != "s" {
		t.Errorf("server = %v", rec["server"])
	}
	if rec["err"] != nil {
		t.Errorf("success must omit err, got %v", rec["err"])
	}
	if _, ok := rec["duration_ms"].(float64); !ok {
		t.Errorf("duration_ms = %v", rec["duration_ms"])
	}
	if _, ok := rec["tools"].(float64); !ok {
		t.Errorf("tools = %v", rec["tools"])
	}
}

func TestManager_ToggleTool_AndAllowFilter(t *testing.T) {
	srv := newStreamableTestServer()
	t.Cleanup(srv.Close)

	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)
	mgr.SetConfigPath("")
	mgr.Connect(t.Context(), map[string]config.MCPServerConfig{
		"s": {
			Type:       "streamable-http",
			URL:        srv.URL(),
			Enabled:    true,
			AllowTools: []string{"read_file"},
		},
	})
	t.Cleanup(func() { mgr.Close(t.Context()) })

	if !mgr.IsToolEnabled("s", "read_file") {
		t.Fatal("read_file should be registered via AllowTools")
	}
	enabled, err := mgr.ToggleTool(t.Context(), "s", "read_file")
	if err != nil {
		t.Fatalf("ToggleTool disable: %v", err)
	}
	if enabled {
		t.Fatal("ToggleTool: want disabled")
	}
	if mgr.IsToolEnabled("s", "read_file") {
		t.Fatal("read_file should be unregistered")
	}
	enabled, err = mgr.ToggleTool(t.Context(), "s", "read_file")
	if err != nil {
		t.Fatalf("ToggleTool enable: %v", err)
	}
	if !enabled {
		t.Fatal("ToggleTool: want enabled")
	}

	cfg := mgr.Configs()["s"]
	mgr.UpdateConfig("s", cfg)
	if len(mgr.Configs()) != 1 {
		t.Fatalf("Configs len = %d, want 1", len(mgr.Configs()))
	}
}

func TestManager_Enable_NotConfigured(t *testing.T) {
	t.Parallel()
	mgr := mcp.NewManager(tool.NewRegistry())
	if err := mgr.Enable(t.Context(), "ghost"); err == nil {
		t.Fatal("Enable missing server: want error")
	}
}

func TestManager_Connect_BlockTools(t *testing.T) {
	srv := newStreamableTestServer()
	t.Cleanup(srv.Close)

	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)
	mgr.Connect(t.Context(), map[string]config.MCPServerConfig{
		"s": {
			Type:       "streamable-http",
			URL:        srv.URL(),
			Enabled:    true,
			BlockTools: []string{"read_file"},
		},
	})
	t.Cleanup(func() { mgr.Close(t.Context()) })
	if mgr.IsToolEnabled("s", "read_file") {
		t.Fatal("blocked tool should not be registered")
	}
}

func TestManager_Connect_DialErrors(t *testing.T) {
	t.Parallel()
	mgr := mcp.NewManager(tool.NewRegistry())
	mgr.Connect(t.Context(), map[string]config.MCPServerConfig{
		"bad-type": {Type: "ftp", URL: "http://example", Enabled: true},
		"no-url":   {Type: "sse", Enabled: true},
		"sse-bad":  {Type: "sse", URL: "http://127.0.0.1:1", Enabled: true},
		"no-http":  {Type: "streamable", Enabled: true},
	})
	t.Cleanup(func() { mgr.Close(t.Context()) })
	for _, name := range []string{"bad-type", "no-url", "sse-bad", "no-http"} {
		s := mgr.State(name)
		if s == nil || s.Status != mcp.StatusError {
			t.Errorf("%s: %+v, want error", name, s)
		}
	}
}
