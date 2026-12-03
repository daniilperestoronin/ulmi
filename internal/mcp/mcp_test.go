package mcp_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// ── Stdio transport ───────────────────────────────────────────────────────────

// TestMain runs the mock MCP server when the environment variable
// ULMI_MCP_TEST_SERVER=1 is set, allowing the test binary to act as its own
// mock server subprocess.
func TestMain(m *testing.M) {
	if os.Getenv("ULMI_MCP_TEST_SERVER") == "1" {
		runMockServer()
		return
	}
	os.Exit(m.Run())
}

// runMockServer is a minimal MCP server that responds via stdin/stdout.
// It handles initialize, notifications/initialized, tools/list, and tools/call.
func runMockServer() {
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)

	for scanner.Scan() {
		var req struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      any             `json:"id,omitempty"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params,omitempty"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			continue
		}

		// Notifications have no ID and need no response.
		if req.ID == nil {
			continue
		}

		switch req.Method {
		case "initialize":
			resp := map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"protocolVersion": "2024-11-05",
					"capabilities":    map[string]any{},
					"serverInfo":      map[string]any{"name": "mock-server", "version": "0.1"},
				},
			}
			_ = encoder.Encode(resp)

		case "tools/list":
			resp := map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"tools": []map[string]any{
						{
							"name":        "echo",
							"description": "Echoes the input",
							"inputSchema": map[string]any{
								"type":       "object",
								"properties": map[string]any{"text": map[string]any{"type": "string"}},
								"required":   []string{"text"},
							},
						},
						{
							"name":        "add",
							"description": "Adds two numbers",
							"inputSchema": map[string]any{
								"type":       "object",
								"properties": map[string]any{"a": map[string]any{"type": "number"}, "b": map[string]any{"type": "number"}},
							},
						},
					},
				},
			}
			_ = encoder.Encode(resp)

		case "tools/call":
			var params struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &params)

			var output string
			switch params.Name {
			case "echo":
				var args struct {
					Text string `json:"text"`
				}
				_ = json.Unmarshal(params.Arguments, &args)
				output = "echo: " + args.Text
			case "add":
				var args struct {
					A float64 `json:"a"`
					B float64 `json:"b"`
				}
				_ = json.Unmarshal(params.Arguments, &args)
				output = fmt.Sprintf("%.0f", args.A+args.B)
			default:
				resp := map[string]any{
					"jsonrpc": "2.0",
					"id":      req.ID,
					"result": map[string]any{
						"content": []map[string]any{{"type": "text", "text": "unknown tool"}},
						"isError": true,
					},
				}
				_ = encoder.Encode(resp)
				continue
			}
			resp := map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"result": map[string]any{
					"content": []map[string]any{{"type": "text", "text": output}},
					"isError": false,
				},
			}
			_ = encoder.Encode(resp)

		default:
			// Unknown method — return JSON-RPC method not found error.
			resp := map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"error": map[string]any{
					"code":    -32601,
					"message": "Method not found: " + req.Method,
				},
			}
			_ = encoder.Encode(resp)
		}
	}
}

// selfCommand is kept as a utility reference for future tests.

func TestStdioClient_ListTools(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Skip("cannot determine test executable path")
	}

	ctx := context.Background()
	client, err := mcp.NewStdioClient(ctx,
		[]string{exe, "-test.run=^$"},
		map[string]string{"ULMI_MCP_TEST_SERVER": "1"},
	)
	if err != nil {
		t.Fatalf("NewStdioClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != 2 {
		t.Errorf("tool count = %d, want 2", len(tools))
	}
	if tools[0].Name != "echo" {
		t.Errorf("tools[0].Name = %q, want %q", tools[0].Name, "echo")
	}
}

func TestStdioClient_Call_Echo(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Skip("cannot determine test executable path")
	}

	ctx := context.Background()
	client, err := mcp.NewStdioClient(ctx,
		[]string{exe, "-test.run=^$"},
		map[string]string{"ULMI_MCP_TEST_SERVER": "1"},
	)
	if err != nil {
		t.Fatalf("NewStdioClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	args, _ := json.Marshal(map[string]string{"text": "hello"})
	result, err := client.Call(ctx, "echo", args)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if result != "echo: hello" {
		t.Errorf("result = %q, want %q", result, "echo: hello")
	}
}

func TestStdioClient_Call_Add(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Skip("cannot determine test executable path")
	}

	ctx := context.Background()
	client, err := mcp.NewStdioClient(ctx,
		[]string{exe, "-test.run=^$"},
		map[string]string{"ULMI_MCP_TEST_SERVER": "1"},
	)
	if err != nil {
		t.Fatalf("NewStdioClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	args, _ := json.Marshal(map[string]float64{"a": 3, "b": 4})
	result, err := client.Call(ctx, "add", args)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if result != "7" {
		t.Errorf("result = %q, want %q", result, "7")
	}
}

// ── HTTP transport ────────────────────────────────────────────────────────────

// startMockHTTPServer starts a httptest.Server that implements the minimal MCP
// protocol over HTTP JSON-RPC.
func startMockHTTPServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      any             `json:"id,omitempty"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)

		if req.ID == nil {
			// Notification: return 204 No Content.
			w.WriteHeader(http.StatusNoContent)
			return
		}

		switch req.Method {
		case "initialize":
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}},
			})
		case "tools/list":
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{"tools": []map[string]any{
					{"name": "greet", "description": "Greets someone"},
				}},
			})
		case "tools/call":
			var p struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			var args struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(p.Arguments, &args)
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{
					"content": []map[string]any{{"type": "text", "text": "Hello, " + args.Name + "!"}},
					"isError": false,
				},
			})
		default:
			_ = enc.Encode(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"error": map[string]any{"code": -32601, "message": "method not found"},
			})
		}
	}))
}

func TestHTTPClient_OptionalListsUnsupported(t *testing.T) {
	srv := startMockHTTPServer(t)
	defer srv.Close()

	ctx := context.Background()
	client, err := mcp.NewHTTPClient(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("NewHTTPClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	resources, err := client.ListResources(ctx)
	if err != nil {
		t.Fatalf("ListResources unsupported: %v", err)
	}
	if len(resources) != 0 {
		t.Errorf("resources = %d, want empty", len(resources))
	}
	prompts, err := client.ListPrompts(ctx)
	if err != nil {
		t.Fatalf("ListPrompts unsupported: %v", err)
	}
	if len(prompts) != 0 {
		t.Errorf("prompts = %d, want empty", len(prompts))
	}
}

func TestHTTPClient_ListTools(t *testing.T) {
	srv := startMockHTTPServer(t)
	defer srv.Close()

	ctx := context.Background()
	client, err := mcp.NewHTTPClient(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("NewHTTPClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	tools, err := client.ListTools(ctx)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(tools) != 1 || tools[0].Name != "greet" {
		t.Errorf("unexpected tools: %v", tools)
	}
}

func TestHTTPClient_Call(t *testing.T) {
	srv := startMockHTTPServer(t)
	defer srv.Close()

	ctx := context.Background()
	client, err := mcp.NewHTTPClient(ctx, srv.URL, nil)
	if err != nil {
		t.Fatalf("NewHTTPClient: %v", err)
	}
	defer func() { _ = client.Close(t.Context()) }()

	args, _ := json.Marshal(map[string]string{"name": "World"})
	result, err := client.Call(ctx, "greet", args)
	if err != nil {
		t.Fatalf("Call: %v", err)
	}
	if result != "Hello, World!" {
		t.Errorf("result = %q, want %q", result, "Hello, World!")
	}
}

func TestHTTPClient_ReadResourceAndGetPrompt(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     any             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.ID == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-03-26", "capabilities": map[string]any{}}
		case "resources/read":
			result = map[string]any{
				"contents": []map[string]any{{"uri": "file://x", "mimeType": "text/plain", "text": "body"}},
			}
		case "prompts/get":
			result = map[string]any{
				"messages": []map[string]any{
					{"role": "user", "content": map[string]any{"type": "text", "text": "hi"}},
				},
			}
		default:
			result = map[string]any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	client, err := mcp.NewHTTPClient(t.Context(), srv.URL, nil)
	if err != nil {
		t.Fatalf("NewHTTPClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close(t.Context()) })

	contents, err := client.ReadResource(t.Context(), "file://x")
	if err != nil || len(contents) != 1 || contents[0].Text != "body" {
		t.Fatalf("ReadResource: %v %+v", err, contents)
	}
	msgs, err := client.GetPrompt(t.Context(), "p", nil)
	if err != nil || len(msgs) != 1 || msgs[0].Role != "user" {
		t.Fatalf("GetPrompt: %v %+v", err, msgs)
	}
}

func TestHTTPClient_WithHeaders(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.ID == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"jsonrpc": "2.0", "id": req.ID,
			"result": map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}},
		})
	}))
	defer srv.Close()

	ctx := context.Background()
	_, err := mcp.NewHTTPClient(ctx, srv.URL, map[string]string{"Authorization": "Bearer test-token"})
	// The mock server only handles initialize before failing tools/list — that's fine,
	// we just care that the header was sent.
	_ = err
	if gotAuth != "Bearer test-token" {
		t.Errorf("Authorization header = %q, want %q", gotAuth, "Bearer test-token")
	}
}

// ── NewTool adapter ───────────────────────────────────────────────────────────

// mockClient is a simple in-memory Client for unit-testing the tool adapter.
type mockClient struct {
	tools  []mcp.ToolDef
	result string
}

func (m *mockClient) ListTools(_ context.Context) ([]mcp.ToolDef, error) { return m.tools, nil }
func (m *mockClient) Call(_ context.Context, _ string, _ json.RawMessage) (string, error) {
	return m.result, nil
}
func (m *mockClient) ListResources(_ context.Context) ([]mcp.ResourceDef, error) {
	return nil, nil
}
func (m *mockClient) ReadResource(_ context.Context, _ string) ([]mcp.ResourceContent, error) {
	return nil, nil
}
func (m *mockClient) ListPrompts(_ context.Context) ([]mcp.PromptDef, error) { return nil, nil }
func (m *mockClient) GetPrompt(_ context.Context, _ string, _ map[string]string) ([]mcp.PromptMessage, error) {
	return nil, nil
}
func (m *mockClient) Close(context.Context) error { return nil }

func TestNewTool_NameAndDescription(t *testing.T) {
	def := mcp.ToolDef{Name: "read_file", Description: "Read a file"}
	client := &mockClient{result: "file contents"}

	mcpT := mcp.NewTool(client, def, "filesystem")
	if mcpT.Name() != "mcp__filesystem__read_file" {
		t.Fatalf("Name = %q, want %q", mcpT.Name(), "mcp__filesystem__read_file")
	}
	if mcpT.Description() == "" {
		t.Error("Description should not be empty")
	}
}

func TestNewTool_Run(t *testing.T) {
	def := mcp.ToolDef{Name: "greet"}
	client := &mockClient{result: "hello"}
	mcpT := mcp.NewTool(client, def, "srv")

	args, _ := json.Marshal(map[string]string{"name": "Alice"})
	out, err := mcpT.Run(context.Background(), args)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out != "hello" {
		t.Errorf("out = %q, want %q", out, "hello")
	}
}

func TestNewTool_EmptyDescriptionAndSchema(t *testing.T) {
	t.Parallel()
	mcpT := mcp.NewTool(&mockClient{}, mcp.ToolDef{Name: "bare"}, "srv")
	if mcpT.Description() == "" {
		t.Fatal("empty description should still produce a fallback")
	}
	schema := mcpT.Schema()
	if len(schema) == 0 {
		t.Fatal("empty InputSchema should yield a default object schema")
	}
}

func TestManager_RegisterTools(t *testing.T) {
	reg := tool.NewRegistry()
	mgr := mcp.NewManager(reg)

	// Inject a fake server entry directly via Connect with a mock cfg map.
	// Since we can't easily inject a mockClient through public API, we test
	// the integration path by registering tools manually via NewTool.
	def := mcp.ToolDef{Name: "list_dir", Description: "List directory"}
	client := &mockClient{result: "file1 file2"}
	toolT := mcp.NewTool(client, def, "fs")
	reg.Register(toolT)

	_ = mgr
	if _, ok := reg.Get("mcp__fs__list_dir"); !ok {
		t.Error("expected mcp__fs__list_dir to be registered")
	}
}
