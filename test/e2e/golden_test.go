//go:build e2e

// Package e2e — golden-file CLI tests using a mock LLM provider.
//
// These tests run the real ulmi binary against a local HTTP server that
// implements a minimal OpenAI-compatible streaming API.  They validate the
// full CLI pipeline (config → engine → tools → output) without requiring
// any cloud credentials or Ollama installation.
//
// # Running
//
//	go test -tags e2e -v -run TestE2E_Mock -timeout 2m ./test/e2e/...
//
// # Golden files
//
// Each test scenario compares CLI output against expected patterns stored
// in testdata/golden/<name>.txt.  A file contains one assertion per line:
//
//   - Lines starting with "+" assert the string IS present in the output.
//   - Lines starting with "-" assert the string is NOT present.
//   - Blank lines and lines starting with "#" are ignored.
//
// Run with UPDATE_GOLDEN=1 to regenerate the golden files from the current
// output (useful after intentional behaviour changes).
package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// ── Mock OpenAI server ────────────────────────────────────────────────────────

// mockResponse is a canned response served by the mock OpenAI server.
type mockResponse struct {
	// Content is the full assistant message text returned by the "model".
	Content string
	// ToolCalls is an optional list of tool calls the model wants to make.
	ToolCalls []mockToolCall
}

type mockToolCall struct {
	ID       string
	Function string
	Args     string
}

// startMockOpenAI starts a local HTTP server that speaks a minimal subset of
// the OpenAI streaming chat completions API.  It serves canned responses from
// the responses slice in order; if more requests arrive than responses, the
// last entry is repeated.
func startMockOpenAI(t *testing.T, responses []mockResponse) *httptest.Server {
	t.Helper()
	idx := 0

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		if len(responses) == 0 {
			// Serve an empty content response when no canned responses are configured.
			fmt.Fprintf(w, "data: %s\n\n", makeStreamChunk("(no response)", nil))
			fmt.Fprintf(w, "data: [DONE]\n\n")
			return
		}

		resp := responses[min(idx, len(responses)-1)]
		idx++

		// Detect streaming vs. non-streaming from request body.
		var reqBody struct {
			Stream bool `json:"stream"`
		}
		_ = json.NewDecoder(r.Body).Decode(&reqBody)

		if !reqBody.Stream {
			// Return a regular (non-streaming) JSON response.
			w.Header().Set("Content-Type", "application/json")
			payload := map[string]any{
				"id":      "chatcmpl-mock",
				"object":  "chat.completion",
				"created": time.Now().Unix(),
				"model":   "gpt-4o-mock",
				"choices": []map[string]any{{
					"index": 0,
					"message": map[string]any{
						"role":    "assistant",
						"content": resp.Content,
					},
					"finish_reason": "stop",
				}},
				"usage": map[string]any{
					"prompt_tokens":     10,
					"completion_tokens": 5,
					"total_tokens":      15,
				},
			}
			json.NewEncoder(w).Encode(payload) //nolint:errcheck
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Transfer-Encoding", "chunked")

		flusher, _ := w.(http.Flusher)

		if len(resp.ToolCalls) > 0 {
			// Emit tool-call delta chunks.
			for i, tc := range resp.ToolCalls {
				chunk := makeStreamChunk("", []openAIToolCallDelta{{
					Index: i,
					ID:    tc.ID,
					Type:  "function",
					Function: openAIFunctionDelta{
						Name:      tc.Function,
						Arguments: tc.Args,
					},
				}})
				fmt.Fprintf(w, "data: %s\n\n", chunk)
				if flusher != nil {
					flusher.Flush()
				}
			}
		} else {
			// Stream content word by word.
			words := strings.Fields(resp.Content)
			for i, word := range words {
				text := word
				if i < len(words)-1 {
					text += " "
				}
				chunk := makeStreamChunk(text, nil)
				fmt.Fprintf(w, "data: %s\n\n", chunk)
				if flusher != nil {
					flusher.Flush()
				}
			}
		}
		fmt.Fprintf(w, "data: [DONE]\n\n")
		if flusher != nil {
			flusher.Flush()
		}
	}))

	t.Cleanup(srv.Close)
	return srv
}

type streamChunk struct {
	ID      string              `json:"id"`
	Object  string              `json:"object"`
	Created int64               `json:"created"`
	Model   string              `json:"model"`
	Choices []openAIChunkChoice `json:"choices"`
}

type openAIChunkChoice struct {
	Index        int            `json:"index"`
	Delta        openAIDeltaMsg `json:"delta"`
	FinishReason *string        `json:"finish_reason"`
}

type openAIDeltaMsg struct {
	Role      string                `json:"role,omitempty"`
	Content   string                `json:"content,omitempty"`
	ToolCalls []openAIToolCallDelta `json:"tool_calls,omitempty"`
}

type openAIToolCallDelta struct {
	Index    int                 `json:"index"`
	ID       string              `json:"id,omitempty"`
	Type     string              `json:"type,omitempty"`
	Function openAIFunctionDelta `json:"function,omitempty"`
}

type openAIFunctionDelta struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

func makeStreamChunk(content string, toolCalls []openAIToolCallDelta) string {
	chunk := streamChunk{
		ID:      "chatcmpl-mock",
		Object:  "chat.completion.chunk",
		Created: time.Now().Unix(),
		Model:   "gpt-4o-mock",
		Choices: []openAIChunkChoice{{
			Index: 0,
			Delta: openAIDeltaMsg{
				Content:   content,
				ToolCalls: toolCalls,
			},
		}},
	}
	b, _ := json.Marshal(chunk)
	return string(b)
}

// mockConfig writes a ulmi.yaml that points to the mock OpenAI server.
// The OpenAI provider appends /chat/completions to base_url, so we append /v1
// to ensure the full path is srv.URL/v1/chat/completions.
func mockConfig(t *testing.T, dir, serverURL string) string {
	t.Helper()
	cfg := fmt.Sprintf(`model: openai/gpt-4o-mock
providers:
  openai:
    api_key: mock-key
    base_url: %s/v1
permissions:
  edit: allow
  bash: allow
  tools:
    write: allow
`, serverURL)
	path := filepath.Join(dir, "ulmi.yaml")
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatalf("write mock config: %v", err)
	}
	return path
}

// ── Golden file helpers ───────────────────────────────────────────────────────

// assertGolden checks output against the golden file at testdata/golden/<name>.txt.
// When UPDATE_GOLDEN=1 is set, the file is regenerated instead.
func assertGolden(t *testing.T, name, output string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name+".txt")

	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir golden: %v", err)
		}
		if err := os.WriteFile(path, []byte(output), 0o644); err != nil {
			t.Fatalf("write golden: %v", err)
		}
		t.Logf("updated golden file: %s", path)
		return
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("golden file %s not found — run with UPDATE_GOLDEN=1 to create", path)
	}

	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		switch {
		case strings.HasPrefix(line, "+"):
			want := strings.TrimSpace(line[1:])
			if !strings.Contains(output, want) {
				t.Errorf("golden %s: expected %q in output:\n---\n%s\n---", name, want, output)
			}
		case strings.HasPrefix(line, "-"):
			notWant := strings.TrimSpace(line[1:])
			if strings.Contains(output, notWant) {
				t.Errorf("golden %s: unexpected %q in output:\n---\n%s\n---", name, notWant, output)
			}
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ── Tests ─────────────────────────────────────────────────────────────────────

// TestE2E_Mock_Version verifies the version command against the golden file.
func TestE2E_Mock_Version(t *testing.T) {
	out := ulmi(t, nil, "version")
	assertGolden(t, "version", out)
}

// TestE2E_Mock_Help verifies the help output against the golden file.
func TestE2E_Mock_Help(t *testing.T) {
	out := ulmi(t, nil, "--help")
	assertGolden(t, "help", out)
}

// TestE2E_Mock_ConfigInit verifies config init produces a valid YAML file.
func TestE2E_Mock_ConfigInit(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	out := ulmi(t, nil, "config", "init", "--output", cfgPath)

	data, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("config not created: %v", err)
	}
	assertGolden(t, "config_init_output", out)
	assertGolden(t, "config_init_file", string(data))
}

// TestE2E_Mock_RunSimple verifies that `ulmi run` streams the mock response
// and exits cleanly without Ollama.
func TestE2E_Mock_RunSimple(t *testing.T) {
	srv := startMockOpenAI(t, []mockResponse{
		{Content: "Hello from the mock model!"},
	})
	dir := t.TempDir()
	cfgPath := mockConfig(t, dir, srv.URL)

	out := ulmi(t,
		[]string{"ULMI_CONFIG=" + cfgPath},
		"run", "Say hello.",
	)

	if !strings.Contains(out, "Hello") && !strings.Contains(out, "mock") {
		t.Errorf("expected mock response in output, got: %q", out)
	}
	t.Logf("run output: %q", out)
}

// TestE2E_Mock_RunJSON verifies --format json produces parseable JSON.
func TestE2E_Mock_RunJSON(t *testing.T) {
	srv := startMockOpenAI(t, []mockResponse{
		{Content: "This is a JSON response."},
	})
	dir := t.TempDir()
	cfgPath := mockConfig(t, dir, srv.URL)

	out := ulmi(t,
		[]string{"ULMI_CONFIG=" + cfgPath},
		"run", "--format", "json", "Say hello.",
	)

	// JSON output must contain content and model fields.
	if !strings.Contains(out, `"content"`) {
		t.Errorf("JSON output missing 'content': %q", out)
	}
	if !strings.Contains(out, `"model"`) {
		t.Errorf("JSON output missing 'model': %q", out)
	}

	// Must be parseable.
	var m map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &m); err != nil {
		t.Errorf("JSON output not parseable: %v\n%s", err, out)
	}
	t.Logf("json run output: %s", out)
}

// TestE2E_Mock_RunNoModel verifies a clear error when the provider is unknown.
func TestE2E_Mock_RunNoModel(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	os.WriteFile(cfgPath, []byte("model: \"ghost-provider/no-model\"\n"), 0o600) //nolint:errcheck

	out := ulmiFail(t, []string{"ULMI_CONFIG=" + cfgPath}, "run", "hello")
	if !strings.Contains(out, "provider") && !strings.Contains(out, "ghost-provider") {
		t.Errorf("expected provider error, got: %q", out)
	}
}

// TestE2E_Mock_ConfigValidate verifies config validate on a known-good file.
func TestE2E_Mock_ConfigValidate(t *testing.T) {
	srv := startMockOpenAI(t, nil)
	dir := t.TempDir()
	cfgPath := mockConfig(t, dir, srv.URL)

	out := ulmi(t, []string{"ULMI_CONFIG=" + cfgPath}, "config", "validate", "--file", cfgPath)
	if !strings.Contains(out, "valid") {
		t.Errorf("expected 'valid' in output, got: %q", out)
	}
}

// TestE2E_Mock_MCPList verifies `ulmi mcp list` works with an empty config.
func TestE2E_Mock_MCPList(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	os.WriteFile(cfgPath, []byte("model: openai/gpt-4o\n"), 0o600) //nolint:errcheck

	out := ulmi(t, []string{"ULMI_CONFIG=" + cfgPath}, "mcp", "list")
	if !strings.Contains(out, "No MCP servers configured.") {
		t.Errorf("expected empty MCP server message, got: %q", out)
	}
}

// TestE2E_Mock_SessionList verifies `ulmi session list` exits cleanly.
func TestE2E_Mock_SessionList(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	sessionsPath := filepath.Join(dir, "sessions.db")
	os.WriteFile(cfgPath, []byte(fmt.Sprintf("model: openai/gpt-4o\nsessions:\n  path: %s\n", sessionsPath)), 0o600) //nolint:errcheck

	out := ulmi(t, []string{"ULMI_CONFIG=" + cfgPath}, "session", "list")
	wantHeader := []string{"ID", "TITLE", "MODEL", "MSGS", "UPDATED"}
	if fields := strings.Fields(out); !slices.Equal(fields, wantHeader) {
		t.Errorf("expected empty session table with header %v, got: %q", wantHeader, out)
	}
}

// TestE2E_Mock_SnapshotList verifies `ulmi snapshot list` exits cleanly.
func TestE2E_Mock_SnapshotList(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ulmi.yaml")
	snapshotsPath := filepath.Join(dir, "snapshots")
	os.WriteFile(cfgPath, []byte(fmt.Sprintf("model: openai/gpt-4o\nsnapshots:\n  path: %s\n", snapshotsPath)), 0o600) //nolint:errcheck

	out := ulmi(t, []string{"ULMI_CONFIG=" + cfgPath}, "snapshot", "list")
	if !strings.Contains(out, "No snapshot entries found for session startup") {
		t.Errorf("expected empty snapshot history message, got: %q", out)
	}
}

// TestE2E_Mock_RunWithFileEdit exercises a real streamed tool-call round trip.
func TestE2E_Mock_RunWithFileEdit(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	targetFile := filepath.Join(dir, "output.txt")
	srv := startMockOpenAI(t, []mockResponse{
		{ToolCalls: []mockToolCall{{ID: "write-1", Function: "write", Args: `{"path":"output.txt","content":"written via run"}`}}},
		{Content: "File written successfully."},
	})
	cfgPath := mockConfig(t, dir, srv.URL)
	out := ulmi(t, []string{"ULMI_CONFIG=" + cfgPath}, "run", "Write output.txt")
	if !strings.Contains(out, "File written successfully.") {
		t.Fatalf("final response: %q", out)
	}
	data, err := os.ReadFile(targetFile)
	if err != nil || string(data) != "written via run" {
		t.Fatalf("written file=%q err=%v", data, err)
	}
}
