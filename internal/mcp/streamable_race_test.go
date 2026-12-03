package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/mcp"
)

func TestStreamableClient_ParallelCallAndListTools_NoRace(t *testing.T) {
	t.Parallel()
	var seq atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		sid := fmt.Sprintf("sess-%d", seq.Add(1))
		w.Header().Set("Mcp-Session-Id", sid)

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
		if req.ID == nil || req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}

		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]any{},
				"serverInfo":      map[string]any{"name": "race", "version": "1"},
			}
		case "tools/list":
			result = map[string]any{"tools": []mcp.ToolDef{{Name: "echo"}}}
		case "tools/call":
			result = map[string]any{
				"content": []map[string]any{{"type": "text", "text": "ok"}},
			}
		default:
			http.Error(w, "unknown method", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result":  result,
		})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client, err := mcp.NewStreamableClient(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("NewStreamableClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close(t.Context()) })

	const workers = 12
	var wg sync.WaitGroup
	wg.Add(workers * 2)
	for range workers {
		go func() {
			defer wg.Done()
			if _, callErr := client.Call(ctx, "echo", json.RawMessage(`{}`)); callErr != nil {
				t.Errorf("Call: %v", callErr)
			}
		}()
		go func() {
			defer wg.Done()
			if _, listErr := client.ListTools(ctx); listErr != nil {
				t.Errorf("ListTools: %v", listErr)
			}
		}()
	}
	wg.Wait()
}
