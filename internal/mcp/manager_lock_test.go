package mcp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestManager_Connect_StatesReadableDuringDial(t *testing.T) {
	t.Parallel()
	started := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-started:
		default:
			close(started)
		}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": map[string]any{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]any{},
				"serverInfo":      map[string]any{"name": "slow", "version": "1"},
			},
		})
	}))
	t.Cleanup(srv.Close)

	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)
	done := make(chan struct{})
	go func() {
		defer close(done)
		mgr.Connect(t.Context(), map[string]config.MCPServerConfig{
			"slow": {Type: "remote", URL: srv.URL, Enabled: true},
		})
	}()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("dial did not start")
	}

	got := make(chan *mcp.ServerState, 1)
	go func() { got <- mgr.State("slow") }()
	select {
	case s := <-got:
		if s == nil {
			t.Fatal("State returned nil during dial")
		}
		if s.Status != mcp.StatusConnecting && s.Status != mcp.StatusError {
			t.Fatalf("status during dial = %q, want connecting", s.Status)
		}
	case <-time.After(time.Second):
		t.Fatal("State blocked while Connect held the manager mutex over I/O")
	}

	close(release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Connect did not finish")
	}
	mgr.Close(t.Context())
}

func TestManager_Close_DoesNotHoldLockOverClientClose(t *testing.T) {
	t.Parallel()
	started := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			select {
			case <-started:
			default:
				close(started)
			}
			<-release
			w.WriteHeader(http.StatusOK)
			return
		}
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Method == "notifications/initialized" {
			w.Header().Set("Mcp-Session-Id", "sess-1")
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Mcp-Session-Id", "sess-1")
		w.Header().Set("Content-Type", "application/json")
		result := any(map[string]any{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]any{},
			"serverInfo":      map[string]any{"name": "s", "version": "1"},
		})
		if req.Method == "tools/list" {
			result = map[string]any{"tools": []any{}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0", "id": req.ID, "result": result,
		})
	}))
	t.Cleanup(srv.Close)

	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)
	mgr.Connect(t.Context(), map[string]config.MCPServerConfig{
		"s": {Type: "streamable-http", URL: srv.URL, Enabled: true},
	})

	done := make(chan struct{})
	go func() {
		defer close(done)
		mgr.Close(t.Context())
	}()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		close(release)
		t.Fatal("session DELETE did not start")
	}

	got := make(chan []mcp.ServerState, 1)
	go func() { got <- mgr.States() }()
	select {
	case <-got:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("States blocked while Close held the manager mutex over I/O")
	}
	close(release)
	<-done
}
