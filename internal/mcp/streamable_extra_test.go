package mcp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/mcp"
)

func TestStreamableClient_HTTPError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	_, err := mcp.NewStreamableClient(t.Context(), srv.URL, nil)
	if err == nil {
		t.Fatal("NewStreamableClient: want HTTP error")
	}
}

func TestStreamableClient_SessionReuse(t *testing.T) {
	t.Parallel()
	var sawSession string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Mcp-Session-Id", "reuse-1")
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusOK)
			return
		}
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if req.Method == "tools/list" {
			sawSession = r.Header.Get("Mcp-Session-Id")
		}
		if req.ID == nil || req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		result := any(map[string]any{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]any{},
			"serverInfo":      map[string]any{"name": "s", "version": "1"},
		})
		if req.Method == "tools/list" {
			result = map[string]any{"tools": []any{}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0", "id": req.ID, "result": result,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	client, err := mcp.NewStreamableClient(t.Context(), srv.URL, nil)
	if err != nil {
		t.Fatalf("NewStreamableClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close(t.Context()) })

	if _, err := client.ListTools(t.Context()); err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if sawSession != "reuse-1" {
		t.Fatalf("tools/list session = %q, want reuse-1", sawSession)
	}
}

func TestStreamableClient_CallErrorFromServer(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Mcp-Session-Id", "err-1")
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.ID == nil || req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if req.Method == "tools/call" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"isError": true,
					"content": []map[string]any{{"type": "text", "text": "boom"}},
				},
			})
			return
		}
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
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	client, err := mcp.NewStreamableClient(t.Context(), srv.URL, nil)
	if err != nil {
		t.Fatalf("NewStreamableClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close(t.Context()) })

	_, err = client.Call(t.Context(), "x", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("Call: want tool error")
	}
}

func TestStreamableClient_Close_NoSession(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.ID == nil || req.Method == "notifications/initialized" {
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
				"serverInfo":      map[string]any{"name": "s", "version": "1"},
			},
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	client, err := mcp.NewStreamableClient(t.Context(), srv.URL, nil)
	if err != nil {
		t.Fatalf("NewStreamableClient: %v", err)
	}
	start := time.Now()
	if err := client.Close(t.Context()); err != nil {
		t.Fatalf("Close with no session: %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("Close with no session should return immediately")
	}
}
