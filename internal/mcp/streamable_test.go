package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/mcp"
)

// streamableTestServer emulates a Streamable HTTP MCP server.
type streamableTestServer struct {
	tools     []mcp.ToolDef
	resources []mcp.ResourceDef
	prompts   []mcp.PromptDef
	sessionID string
	srv       *httptest.Server
}

func newStreamableTestServer() *streamableTestServer {
	s := &streamableTestServer{
		tools: []mcp.ToolDef{
			{Name: "read_file", Description: "Read a file"},
		},
		resources: []mcp.ResourceDef{
			{URI: "file:///readme.md", Name: "readme", MimeType: "text/markdown"},
		},
		prompts: []mcp.PromptDef{
			{Name: "summarize", Description: "Summarize content"},
		},
		sessionID: "test-session-123",
	}
	s.srv = httptest.NewServer(http.HandlerFunc(s.handle))
	return s
}

func (s *streamableTestServer) handle(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodPost:
		s.handlePost(w, r)
	case http.MethodDelete:
		w.WriteHeader(http.StatusOK)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *streamableTestServer) handlePost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      any             `json:"id,omitempty"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	// Notifications.
	if req.ID == nil || req.Method == "notifications/initialized" {
		w.Header().Set("Mcp-Session-Id", s.sessionID)
		w.WriteHeader(http.StatusAccepted)
		return
	}

	var result any
	switch req.Method {
	case "initialize":
		result = map[string]any{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]any{"resources": map[string]any{}, "prompts": map[string]any{}},
			"serverInfo":      map[string]any{"name": "test-streamable", "version": "1.0"},
		}
	case "tools/list":
		result = map[string]any{"tools": s.tools}
	case "tools/call":
		var params struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(req.Params, &params)
		result = map[string]any{
			"content": []map[string]any{{"type": "text", "text": "result:" + params.Name}},
		}
	case "resources/list":
		result = map[string]any{"resources": s.resources}
	case "resources/read":
		var params struct {
			URI string `json:"uri"`
		}
		_ = json.Unmarshal(req.Params, &params)
		result = map[string]any{
			"contents": []map[string]any{
				{"uri": params.URI, "mimeType": "text/plain", "text": "content of " + params.URI},
			},
		}
	case "prompts/list":
		result = map[string]any{"prompts": s.prompts}
	case "prompts/get":
		var params struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(req.Params, &params)
		result = map[string]any{
			"messages": []map[string]any{
				{"role": "user", "content": map[string]any{"type": "text", "text": "prompt:" + params.Name}},
			},
		}
	default:
		resp := map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"error":   map[string]any{"code": -32601, "message": "Method not found"},
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Mcp-Session-Id", s.sessionID)
		_ = json.NewEncoder(w).Encode(resp)
		return
	}

	resp := map[string]any{
		"jsonrpc": "2.0",
		"id":      req.ID,
		"result":  result,
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Mcp-Session-Id", s.sessionID)
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *streamableTestServer) URL() string { return s.srv.URL }
func (s *streamableTestServer) Close()      { s.srv.Close() }

func TestStreamableClient_ListTools(t *testing.T) {
	srv := newStreamableTestServer()
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := mcp.NewStreamableClient(ctx, srv.URL(), nil)
	if err != nil {
		t.Fatalf("NewStreamableClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != 1 || tools[0].Name != "read_file" {
		t.Errorf("unexpected tools: %+v", tools)
	}
}

func TestStreamableClient_Call(t *testing.T) {
	srv := newStreamableTestServer()
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := mcp.NewStreamableClient(ctx, srv.URL(), nil)
	if err != nil {
		t.Fatalf("NewStreamableClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	result, err := client.Call(ctx, "read_file", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if !strings.Contains(result, "result:read_file") {
		t.Errorf("unexpected result: %q", result)
	}
}

func TestStreamableClient_ListResources(t *testing.T) {
	srv := newStreamableTestServer()
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := mcp.NewStreamableClient(ctx, srv.URL(), nil)
	if err != nil {
		t.Fatalf("NewStreamableClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	resources, err := client.ListResources(ctx)
	if err != nil {
		t.Fatalf("ListResources: %v", err)
	}
	if len(resources) != 1 || resources[0].URI != "file:///readme.md" {
		t.Errorf("unexpected resources: %+v", resources)
	}
}

func TestStreamableClient_ReadResource(t *testing.T) {
	srv := newStreamableTestServer()
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := mcp.NewStreamableClient(ctx, srv.URL(), nil)
	if err != nil {
		t.Fatalf("NewStreamableClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	contents, err := client.ReadResource(ctx, "file:///readme.md")
	if err != nil {
		t.Fatalf("ReadResource: %v", err)
	}
	if len(contents) != 1 || !strings.Contains(contents[0].Text, "readme.md") {
		t.Errorf("unexpected contents: %+v", contents)
	}
}

func TestStreamableClient_ListPrompts(t *testing.T) {
	srv := newStreamableTestServer()
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := mcp.NewStreamableClient(ctx, srv.URL(), nil)
	if err != nil {
		t.Fatalf("NewStreamableClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	prompts, err := client.ListPrompts(ctx)
	if err != nil {
		t.Fatalf("ListPrompts: %v", err)
	}
	if len(prompts) != 1 || prompts[0].Name != "summarize" {
		t.Errorf("unexpected prompts: %+v", prompts)
	}
}

func TestStreamableClient_GetPrompt(t *testing.T) {
	srv := newStreamableTestServer()
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := mcp.NewStreamableClient(ctx, srv.URL(), nil)
	if err != nil {
		t.Fatalf("NewStreamableClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	msgs, err := client.GetPrompt(ctx, "summarize", nil)
	if err != nil {
		t.Fatalf("GetPrompt: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Role != "user" {
		t.Errorf("unexpected messages: %+v", msgs)
	}
	if !strings.Contains(msgs[0].Content.Text, "prompt:summarize") {
		t.Errorf("unexpected content: %q", msgs[0].Content.Text)
	}
}

func TestStreamableClient_SSEResponse(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)

		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}

		// For initialize, respond with SSE stream.
		if req.Method == "initialize" {
			resp := map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"protocolVersion": "2025-03-26",
					"capabilities":    map[string]any{},
					"serverInfo":      map[string]any{"name": "sse-test", "version": "1"},
				},
			}
			data, _ := json.Marshal(resp)
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
			return
		}

		// For tools/list, respond with JSON.
		resp := map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result":  map[string]any{"tools": []any{}},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := mcp.NewStreamableClient(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("NewStreamableClient with SSE response: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != 0 {
		t.Errorf("expected 0 tools, got %d", len(tools))
	}
}

func TestStreamableClient_ConnectError(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, err := mcp.NewStreamableClient(ctx, "http://127.0.0.1:1/mcp", nil)
	if err == nil {
		t.Fatal("expected error connecting to bad address")
	}
}

func TestStreamableClient_Headers(t *testing.T) {
	var gotAuth string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if gotAuth == "" {
			gotAuth = r.Header.Get("Authorization")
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
		resp := map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result": map[string]any{
				"protocolVersion": "2025-03-26",
				"capabilities":    map[string]any{},
				"serverInfo":      map[string]any{"name": "t", "version": "1"},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	headers := map[string]string{"Authorization": "Bearer tok123"}
	client, err := mcp.NewStreamableClient(ctx, srv.URL, headers)
	if err != nil {
		t.Fatalf("NewStreamableClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	if gotAuth != "Bearer tok123" {
		t.Errorf("expected Authorization header %q, got %q", "Bearer tok123", gotAuth)
	}
}

func TestStreamableClient_Close_ReturnsNetworkError(t *testing.T) {
	t.Parallel()
	srv := newStreamableTestServer()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	client, err := mcp.NewStreamableClient(ctx, srv.URL(), nil)
	if err != nil {
		t.Fatalf("NewStreamableClient: %v", err)
	}
	srv.Close()

	err = client.Close(t.Context())
	if err == nil {
		t.Fatal("Close after server shutdown: want network error")
	}
}

func TestStreamableClient_Close_Canceled(t *testing.T) {
	t.Parallel()
	srv := newStreamableTestServer()
	defer srv.Close()

	client, err := mcp.NewStreamableClient(t.Context(), srv.URL(), nil)
	if err != nil {
		t.Fatalf("NewStreamableClient: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err = client.Close(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Close: %v, want context.Canceled", err)
	}
}
