package lsp_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/lsp"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// ── Mock server ───────────────────────────────────────────────────────────────

// TestMain re-runs the test binary as a mock LSP server when
// ULMI_LSP_TEST_SERVER=1 is set.
func TestMain(m *testing.M) {
	if os.Getenv("ULMI_LSP_TEST_SERVER") == "1" {
		runMockLSPServer()
		return
	}
	os.Exit(m.Run())
}

// runMockLSPServer is a minimal LSP server that handles the key requests used
// in tests.  It reads Content-Length–framed messages from stdin and writes
// responses to stdout.
func runMockLSPServer() {
	reader := bufio.NewReader(os.Stdin)

	send := func(msg any) {
		body, _ := json.Marshal(msg)
		_, _ = fmt.Fprintf(os.Stdout, "Content-Length: %d\r\n\r\n", len(body))
		os.Stdout.Write(body) //nolint:errcheck
	}

	for {
		// Read Content-Length header.
		contentLen := -1
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				return
			}
			line = strings.TrimRight(line, "\r\n")
			if line == "" {
				break
			}
			const prefix = "Content-Length: "
			if strings.HasPrefix(line, prefix) {
				n := 0
				_, _ = fmt.Sscanf(strings.TrimPrefix(line, prefix), "%d", &n)
				contentLen = n
			}
		}
		if contentLen < 0 {
			return
		}
		body := make([]byte, contentLen)
		if _, err := readFull(reader, body); err != nil {
			return
		}

		var req struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      any             `json:"id,omitempty"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params,omitempty"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			continue
		}

		// Notifications have no ID → no response.
		if req.ID == nil {
			continue
		}

		switch req.Method {
		case "initialize":
			send(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{
					"capabilities": map[string]any{
						"definitionProvider": true,
						"referencesProvider": true,
						"hoverProvider":      true,
					},
				},
			})

		case "shutdown":
			send(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": nil})

		case "textDocument/definition":
			send(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": []map[string]any{
					{
						"uri": "file:///workspace/main.go",
						"range": map[string]any{
							"start": map[string]any{"line": 9, "character": 0},
							"end":   map[string]any{"line": 9, "character": 10},
						},
					},
				},
			})

		case "textDocument/references":
			send(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": []map[string]any{
					{
						"uri": "file:///workspace/main.go",
						"range": map[string]any{
							"start": map[string]any{"line": 5, "character": 3},
							"end":   map[string]any{"line": 5, "character": 10},
						},
					},
					{
						"uri": "file:///workspace/util.go",
						"range": map[string]any{
							"start": map[string]any{"line": 20, "character": 1},
							"end":   map[string]any{"line": 20, "character": 8},
						},
					},
				},
			})

		case "textDocument/hover":
			send(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": map[string]any{
					"contents": map[string]any{
						"kind":  "markdown",
						"value": "```go\nfunc Foo() string\n```\nFoo returns a greeting.",
					},
				},
			})

		case "workspace/symbol":
			send(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": []map[string]any{
					{
						"name": "Foo",
						"kind": 12, // function
						"location": map[string]any{
							"uri": "file:///workspace/main.go",
							"range": map[string]any{
								"start": map[string]any{"line": 9, "character": 0},
								"end":   map[string]any{"line": 9, "character": 10},
							},
						},
					},
				},
			})

		case "textDocument/prepareCallHierarchy":
			send(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": []map[string]any{
					{
						"name": "Foo",
						"kind": 12,
						"uri":  "file:///workspace/main.go",
						"range": map[string]any{
							"start": map[string]any{"line": 9, "character": 0},
							"end":   map[string]any{"line": 9, "character": 10},
						},
						"selectionRange": map[string]any{
							"start": map[string]any{"line": 9, "character": 0},
							"end":   map[string]any{"line": 9, "character": 3},
						},
					},
				},
			})

		case "callHierarchy/incomingCalls":
			send(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": []map[string]any{
					{
						"from": map[string]any{
							"name": "Bar",
							"kind": 12,
							"uri":  "file:///workspace/bar.go",
							"range": map[string]any{
								"start": map[string]any{"line": 15, "character": 0},
								"end":   map[string]any{"line": 15, "character": 10},
							},
							"selectionRange": map[string]any{
								"start": map[string]any{"line": 15, "character": 0},
								"end":   map[string]any{"line": 15, "character": 3},
							},
						},
						"fromRanges": []map[string]any{},
					},
				},
			})

		case "callHierarchy/outgoingCalls":
			send(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"result": []map[string]any{
					{
						"to": map[string]any{
							"name": "Baz",
							"kind": 12,
							"uri":  "file:///workspace/baz.go",
							"range": map[string]any{
								"start": map[string]any{"line": 5, "character": 0},
								"end":   map[string]any{"line": 5, "character": 5},
							},
							"selectionRange": map[string]any{
								"start": map[string]any{"line": 5, "character": 0},
								"end":   map[string]any{"line": 5, "character": 3},
							},
						},
						"fromRanges": []map[string]any{},
					},
				},
			})

		default:
			send(map[string]any{
				"jsonrpc": "2.0", "id": req.ID,
				"error": map[string]any{"code": -32601, "message": "method not found: " + req.Method},
			})
		}
	}
}

func readFull(r *bufio.Reader, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := r.Read(buf[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}

// ── helpers ───────────────────────────────────────────────────────────────────

// selfExe returns the test binary path for re-launching as a mock server.
func selfExe(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Skipf("cannot determine test executable: %v", err)
	}
	return exe
}

// ── Unit tests: detect ────────────────────────────────────────────────────────

func TestDetect_GoProject(t *testing.T) {
	files := []string{
		"main.go", "internal/agent/engine.go", "go.mod",
	}
	srv, ok := lsp.Detect(files)
	if !ok {
		t.Skip("gopls not found on PATH; skipping detect test")
	}
	if srv.Command[0] != "gopls" {
		t.Errorf("expected gopls, got %q", srv.Command[0])
	}
	if srv.Language != "Go" {
		t.Errorf("expected language Go, got %q", srv.Language)
	}
}

func TestDetect_TypeScriptProject(t *testing.T) {
	files := []string{"src/index.ts", "src/app.tsx", "package.json"}
	_, _ = lsp.Detect(files)
	// Don't assert binary availability; just verify the function returns without panic.
	t.Log("Detect returned without panic")
}

func TestDetect_EmptyFiles(t *testing.T) {
	_, ok := lsp.Detect(nil)
	if ok {
		t.Error("expected Detect(nil) to return false")
	}
}

func TestDetect_UnknownExtensions(t *testing.T) {
	_, ok := lsp.Detect([]string{"readme.txt", "data.csv"})
	if ok {
		t.Error("expected no server for unknown extensions")
	}
}

func TestDetectForLanguage_Go(t *testing.T) {
	srv, ok := lsp.DetectForLanguage("go")
	if !ok {
		t.Skip("gopls not found on PATH")
	}
	if !strings.Contains(srv.Language, "Go") {
		t.Errorf("language = %q, want Go", srv.Language)
	}
}

func TestDetectForLanguage_ExtensionPrefix(t *testing.T) {
	// ".go" with dot prefix should also work.
	srv, ok := lsp.DetectForLanguage(".go")
	if !ok {
		t.Skip("gopls not found on PATH")
	}
	_ = srv
}

func TestDetectForLanguage_Unknown(t *testing.T) {
	_, ok := lsp.DetectForLanguage("brainfuck")
	if ok {
		t.Error("expected false for unknown language")
	}
}

func TestKnownServers_NotEmpty(t *testing.T) {
	servers := lsp.KnownServers()
	if len(servers) == 0 {
		t.Error("KnownServers should return at least one entry")
	}
	for _, s := range servers {
		if s.Language == "" || len(s.Command) == 0 || len(s.Extensions) == 0 {
			t.Errorf("incomplete server entry: %+v", s)
		}
	}
}

// ── Unit tests: protocol helpers ──────────────────────────────────────────────

func TestSymbolKind_String(t *testing.T) {
	cases := []struct {
		kind lsp.SymbolKind
		want string
	}{
		{lsp.SymbolKindFunction, "function"},
		{lsp.SymbolKindClass, "class"},
		{lsp.SymbolKindStruct, "struct"},
		{lsp.SymbolKind(99), "unknown"},
	}
	for _, tc := range cases {
		if got := tc.kind.String(); got != tc.want {
			t.Errorf("SymbolKind(%d).String() = %q, want %q", tc.kind, got, tc.want)
		}
	}
}

// ── Integration tests: Manager + mock LSP server ──────────────────────────────

func TestManager_Definition(t *testing.T) {
	exe := selfExe(t)
	ctx := context.Background()

	mgr := lsp.NewManager("/workspace", []string{exe, "-test.run=^$"})
	t.Setenv("ULMI_LSP_TEST_SERVER", "1")
	defer mgr.Close(t.Context())

	locs, err := mgr.Definition(ctx, "/workspace/main.go", 5, 3)
	if err != nil {
		t.Fatalf("Definition: %v", err)
	}
	if len(locs) == 0 {
		t.Fatal("expected at least one location")
	}
	if !strings.Contains(locs[0].URI, "main.go") {
		t.Errorf("location URI = %q, expected to contain 'main.go'", locs[0].URI)
	}
}

func TestManager_References(t *testing.T) {
	exe := selfExe(t)
	ctx := context.Background()

	mgr := lsp.NewManager("/workspace", []string{exe, "-test.run=^$"})
	t.Setenv("ULMI_LSP_TEST_SERVER", "1")
	defer mgr.Close(t.Context())

	locs, err := mgr.References(ctx, "/workspace/main.go", 5, 3)
	if err != nil {
		t.Fatalf("References: %v", err)
	}
	if len(locs) != 2 {
		t.Errorf("references count = %d, want 2", len(locs))
	}
}

func TestManager_Hover(t *testing.T) {
	exe := selfExe(t)
	ctx := context.Background()

	mgr := lsp.NewManager("/workspace", []string{exe, "-test.run=^$"})
	t.Setenv("ULMI_LSP_TEST_SERVER", "1")
	defer mgr.Close(t.Context())

	text, err := mgr.Hover(ctx, "/workspace/main.go", 9, 0)
	if err != nil {
		t.Fatalf("Hover: %v", err)
	}
	if !strings.Contains(text, "Foo") {
		t.Errorf("hover text = %q, want to contain 'Foo'", text)
	}
}

func TestManager_Symbols(t *testing.T) {
	exe := selfExe(t)
	ctx := context.Background()

	mgr := lsp.NewManager("/workspace", []string{exe, "-test.run=^$"})
	t.Setenv("ULMI_LSP_TEST_SERVER", "1")
	defer mgr.Close(t.Context())

	syms, err := mgr.Symbols(ctx, "Foo")
	if err != nil {
		t.Fatalf("Symbols: %v", err)
	}
	if len(syms) == 0 {
		t.Fatal("expected at least one symbol")
	}
	if syms[0].Name != "Foo" {
		t.Errorf("symbol name = %q, want %q", syms[0].Name, "Foo")
	}
}

func TestManager_CallHierarchy_Incoming(t *testing.T) {
	exe := selfExe(t)
	ctx := context.Background()

	mgr := lsp.NewManager("/workspace", []string{exe, "-test.run=^$"})
	t.Setenv("ULMI_LSP_TEST_SERVER", "1")
	defer mgr.Close(t.Context())

	items, err := mgr.CallHierarchyPrepare(ctx, "/workspace/main.go", 9, 0)
	if err != nil {
		t.Fatalf("CallHierarchyPrepare: %v", err)
	}
	if len(items) == 0 {
		t.Fatal("expected at least one item")
	}

	calls, err := mgr.IncomingCalls(ctx, items[0])
	if err != nil {
		t.Fatalf("IncomingCalls: %v", err)
	}
	if len(calls) == 0 {
		t.Fatal("expected at least one incoming call")
	}
	if calls[0].From.Name != "Bar" {
		t.Errorf("caller name = %q, want %q", calls[0].From.Name, "Bar")
	}
}

func TestManager_CallHierarchy_Outgoing(t *testing.T) {
	exe := selfExe(t)
	ctx := context.Background()

	mgr := lsp.NewManager("/workspace", []string{exe, "-test.run=^$"})
	t.Setenv("ULMI_LSP_TEST_SERVER", "1")
	defer mgr.Close(t.Context())

	items, err := mgr.CallHierarchyPrepare(ctx, "/workspace/main.go", 9, 0)
	if err != nil {
		t.Fatalf("CallHierarchyPrepare: %v", err)
	}

	calls, err := mgr.OutgoingCalls(ctx, items[0])
	if err != nil {
		t.Fatalf("OutgoingCalls: %v", err)
	}
	if len(calls) == 0 {
		t.Fatal("expected at least one outgoing call")
	}
	if calls[0].To.Name != "Baz" {
		t.Errorf("callee name = %q, want %q", calls[0].To.Name, "Baz")
	}
}

// ── Integration tests: tool.Tool implementations ──────────────────────────────

func buildToolRegistry(t *testing.T) (*lsp.Manager, *tool.Registry) {
	t.Helper()
	exe := selfExe(t)
	t.Setenv("ULMI_LSP_TEST_SERVER", "1")
	mgr := lsp.NewManager("/workspace", []string{exe, "-test.run=^$"})

	reg := tool.NewRegistry()
	for _, tl := range lsp.Tools(mgr) {
		reg.Register(tl)
	}
	return mgr, reg
}

func TestTools_AllRegistered(t *testing.T) {
	mgr, reg := buildToolRegistry(t)
	defer mgr.Close(t.Context())

	expected := []string{
		"lsp_definition", "lsp_references", "lsp_hover",
		"lsp_symbols", "lsp_call_hierarchy",
	}
	for _, name := range expected {
		if _, ok := reg.Get(name); !ok {
			t.Errorf("tool %q not registered", name)
		}
	}
}

func TestTool_DefinitionRun(t *testing.T) {
	mgr, reg := buildToolRegistry(t)
	defer mgr.Close(t.Context())

	params, _ := json.Marshal(map[string]any{"file": "/workspace/main.go", "line": 5, "column": 3})
	result := reg.Execute(context.Background(), "c1", "lsp_definition", params)
	if result.IsError {
		t.Fatalf("lsp_definition error: %s", result.Output)
	}
	if !strings.Contains(result.Output, "main.go") {
		t.Errorf("output = %q, want to contain 'main.go'", result.Output)
	}
}

func TestTool_HoverRun(t *testing.T) {
	mgr, reg := buildToolRegistry(t)
	defer mgr.Close(t.Context())

	params, _ := json.Marshal(map[string]any{"file": "/workspace/main.go", "line": 9, "column": 0})
	result := reg.Execute(context.Background(), "c1", "lsp_hover", params)
	if result.IsError {
		t.Fatalf("lsp_hover error: %s", result.Output)
	}
	if !strings.Contains(result.Output, "Foo") {
		t.Errorf("hover output = %q, want to contain 'Foo'", result.Output)
	}
}

func TestTool_SymbolsRun(t *testing.T) {
	mgr, reg := buildToolRegistry(t)
	defer mgr.Close(t.Context())

	params, _ := json.Marshal(map[string]string{"query": "Foo"})
	result := reg.Execute(context.Background(), "c1", "lsp_symbols", params)
	if result.IsError {
		t.Fatalf("lsp_symbols error: %s", result.Output)
	}
	if !strings.Contains(result.Output, "Foo") {
		t.Errorf("symbols output = %q, want to contain 'Foo'", result.Output)
	}
}

func TestTool_CallHierarchyRun_Incoming(t *testing.T) {
	mgr, reg := buildToolRegistry(t)
	defer mgr.Close(t.Context())

	params, _ := json.Marshal(map[string]any{
		"file": "/workspace/main.go", "line": 9, "column": 0, "direction": "incoming",
	})
	result := reg.Execute(context.Background(), "c1", "lsp_call_hierarchy", params)
	if result.IsError {
		t.Fatalf("lsp_call_hierarchy error: %s", result.Output)
	}
	if !strings.Contains(result.Output, "Bar") {
		t.Errorf("output = %q, want to contain 'Bar'", result.Output)
	}
}

func TestTool_CallHierarchyRun_InvalidDirection(t *testing.T) {
	mgr, reg := buildToolRegistry(t)
	defer mgr.Close(t.Context())

	params, _ := json.Marshal(map[string]any{
		"file": "/workspace/main.go", "line": 9, "column": 0, "direction": "sideways",
	})
	result := reg.Execute(context.Background(), "c1", "lsp_call_hierarchy", params)
	if !result.IsError {
		t.Fatal("expected error for invalid direction")
	}
}

// ── E2E test: gopls (skipped when not available) ──────────────────────────────

func TestE2E_Gopls(t *testing.T) {
	_, ok := lsp.DetectForLanguage("go")
	if !ok {
		t.Skip("gopls not found on PATH; skipping e2e test")
	}

	// Locate this test file as a real Go source for hover/definition.
	// We only test that the LSP server starts and responds to initialize.
	ctx := context.Background()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	mgr := lsp.NewManager(cwd, []string{"gopls"})
	defer mgr.Close(t.Context())

	// workspace/symbol with a simple query — just verify the round-trip works.
	syms, err := mgr.Symbols(ctx, "Manager")
	if err != nil {
		t.Fatalf("Symbols via gopls: %v", err)
	}
	// We don't assert content (depends on the workspace), only that no error occurred.
	t.Logf("gopls returned %d symbols for query 'Manager'", len(syms))
}

func TestNewClient_RejectsEmptyCommand(t *testing.T) {
	ctx := context.Background()
	for _, cmd := range [][]string{nil, {}, {"  "}} {
		_, err := lsp.NewClient(ctx, cmd, "file:///", nil)
		if err == nil || !strings.Contains(err.Error(), "command must not be empty") {
			t.Errorf("command %q: got %v", cmd, err)
		}
	}
}

func TestClient_Close_Canceled(t *testing.T) {
	exe := selfExe(t)
	t.Setenv("ULMI_LSP_TEST_SERVER", "1")
	client, err := lsp.NewClient(t.Context(), []string{exe, "-test.run=^$"}, "file:///workspace", nil)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err = client.Close(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Close: %v, want context.Canceled", err)
	}
}

func TestClientCapabilities_JSON(t *testing.T) {
	caps := lsp.ClientCapabilities{
		TextDocument: lsp.TextDocumentClientCapabilities{
			Hover: lsp.HoverClientCapabilities{ContentFormat: []string{"markdown"}},
		},
	}
	raw, err := json.Marshal(caps)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	s := string(raw)
	for _, want := range []string{`"textDocument"`, `"hover"`, `"markdown"`, `"workspace"`} {
		if !strings.Contains(s, want) {
			t.Errorf("JSON missing %s: %s", want, s)
		}
	}
}
