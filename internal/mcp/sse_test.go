package mcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/mcp"
)

// sseEvent is sent from the POST handler to the SSE stream handler.
type sseEvent struct {
	data []byte
}

// sseTestServer emulates an MCP SSE server that delivers responses via the
// SSE event stream (not in the POST response body).
type sseTestServer struct {
	mu      sync.Mutex
	tools   []mcp.ToolDef
	srv     *httptest.Server
	eventCh chan sseEvent
}

func newSSETestServer(tools []mcp.ToolDef) *sseTestServer {
	s := &sseTestServer{
		tools:   tools,
		eventCh: make(chan sseEvent, 64),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/sse", s.handleSSE)
	mux.HandleFunc("/messages", s.handleMessages)
	s.srv = httptest.NewServer(mux)
	return s
}

func (s *sseTestServer) handleSSE(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Accept") != "text/event-stream" {
		http.Error(w, "bad accept", http.StatusBadRequest)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming not supported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)

	// Send the endpoint event.
	_, _ = fmt.Fprintf(w, "event: endpoint\ndata: /messages\n\n")
	flusher.Flush()

	// Relay responses from the channel as SSE message events.
	for {
		select {
		case ev := <-s.eventCh:
			_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", ev.data)
			flusher.Flush()
		case <-r.Context().Done():
			return
		}
	}
}

func (s *sseTestServer) handleMessages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      any             `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Notifications don't get a response.
	if req.Method == "notifications/initialized" {
		w.WriteHeader(http.StatusAccepted)
		return
	}

	var result any
	switch req.Method {
	case "initialize":
		result = map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{},
			"serverInfo":      map[string]any{"name": "test-sse-server", "version": "1.0"},
		}
	case "tools/list":
		s.mu.Lock()
		result = map[string]any{"tools": s.tools}
		s.mu.Unlock()
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		_ = json.Unmarshal(req.Params, &params)
		result = map[string]any{
			"content": []map[string]any{
				{"type": "text", "text": "called:" + params.Name},
			},
		}
	default:
		errResp := map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"error":   map[string]any{"code": -32601, "message": "Method not found"},
		}
		data, _ := json.Marshal(errResp)
		s.eventCh <- sseEvent{data: data}
		w.WriteHeader(http.StatusAccepted)
		return
	}

	resp := map[string]any{
		"jsonrpc": "2.0",
		"id":      req.ID,
		"result":  result,
	}
	data, _ := json.Marshal(resp)

	// Send the response via SSE stream.
	s.eventCh <- sseEvent{data: data}

	// Acknowledge the POST.
	w.WriteHeader(http.StatusAccepted)
}

func (s *sseTestServer) URL() string { return s.srv.URL + "/sse" }
func (s *sseTestServer) Close()      { s.srv.Close() }

func TestSSEClient_ListTools(t *testing.T) {
	tools := []mcp.ToolDef{
		{Name: "echo", Description: "echoes input"},
		{Name: "greet", Description: "greets user"},
	}
	srv := newSSETestServer(tools)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := mcp.NewSSEClient(ctx, srv.URL(), nil)
	if err != nil {
		t.Fatalf("NewSSEClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	got, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 tools, got %d", len(got))
	}
	if got[0].Name != "echo" || got[1].Name != "greet" {
		t.Errorf("unexpected tools: %+v", got)
	}
}

func TestSSEClient_Call(t *testing.T) {
	srv := newSSETestServer([]mcp.ToolDef{{Name: "ping"}})
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := mcp.NewSSEClient(ctx, srv.URL(), nil)
	if err != nil {
		t.Fatalf("NewSSEClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	result, err := client.Call(ctx, "ping", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if !strings.Contains(result, "called:ping") {
		t.Errorf("unexpected result: %q", result)
	}
}

func TestSSEClient_Headers(t *testing.T) {
	var gotHeader string
	eventCh := make(chan sseEvent, 16)

	mux := http.NewServeMux()
	mux.HandleFunc("/sse", func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-Test-Header")
		flusher := w.(http.Flusher)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, "event: endpoint\ndata: /messages\n\n")
		flusher.Flush()
		for {
			select {
			case ev := <-eventCh:
				_, _ = fmt.Fprintf(w, "event: message\ndata: %s\n\n", ev.data)
				flusher.Flush()
			case <-r.Context().Done():
				return
			}
		}
	})
	mux.HandleFunc("/messages", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		resp := map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{},
				"serverInfo":      map[string]any{"name": "t", "version": "1"},
			},
		}
		data, _ := json.Marshal(resp)
		eventCh <- sseEvent{data: data}
		w.WriteHeader(http.StatusAccepted)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	headers := map[string]string{"X-Test-Header": "test-value"}
	client, err := mcp.NewSSEClient(ctx, srv.URL+"/sse", headers)
	if err != nil {
		t.Fatalf("NewSSEClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	if gotHeader != "test-value" {
		t.Errorf("expected header %q, got %q", "test-value", gotHeader)
	}
}

func TestSSEClient_ConnectError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, err := mcp.NewSSEClient(ctx, "http://127.0.0.1:1/sse", nil)
	if err == nil {
		t.Fatal("expected error connecting to bad address")
	}
}

func TestResolveEndpoint(t *testing.T) {
	tests := []struct {
		base     string
		endpoint string
		want     string
	}{
		{"http://localhost:8080/sse", "/messages", "http://localhost:8080/messages"},
		{"https://api.example.com/v1/sse", "/v1/messages", "https://api.example.com/v1/messages"},
		{"http://host:3000/sse", "http://other:4000/msg", "http://other:4000/msg"},
	}
	for _, tt := range tests {
		t.Run(tt.base+"_"+tt.endpoint, func(t *testing.T) {
			got := mcp.ResolveEndpointForTest(tt.base, tt.endpoint)
			if got != tt.want {
				t.Errorf("resolveEndpoint(%q, %q) = %q, want %q", tt.base, tt.endpoint, got, tt.want)
			}
		})
	}
}
