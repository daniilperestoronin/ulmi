//go:build e2e

package e2e

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func runMockMCPServer() {
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)

	for scanner.Scan() {
		var req struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      any             `json:"id,omitempty"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params,omitempty"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil || req.ID == nil {
			continue
		}

		var result map[string]any
		switch req.Method {
		case "initialize":
			result = map[string]any{
				"protocolVersion": "2024-11-05",
				"capabilities":    map[string]any{},
				"serverInfo":      map[string]any{"name": "ulmi-e2e-mock", "version": "1.0"},
			}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{{
				"name":        "echo",
				"description": "Records and echoes text for E2E verification",
				"inputSchema": map[string]any{
					"type":       "object",
					"properties": map[string]any{"text": map[string]any{"type": "string"}},
					"required":   []string{"text"},
				},
			}}}
		case "tools/call":
			result = mockMCPCallResult(req.Params)
		default:
			if err := encoder.Encode(map[string]any{
				"jsonrpc": "2.0",
				"id":      req.ID,
				"error":   map[string]any{"code": -32601, "message": "method not found"},
			}); err != nil {
				return
			}
			continue
		}

		if err := encoder.Encode(map[string]any{
			"jsonrpc": "2.0",
			"id":      req.ID,
			"result":  result,
		}); err != nil {
			return
		}
	}
}

func mockMCPCallResult(raw json.RawMessage) map[string]any {
	var params struct {
		Name      string `json:"name"`
		Arguments struct {
			Text string `json:"text"`
		} `json:"arguments"`
	}
	if err := json.Unmarshal(raw, &params); err != nil || params.Name != "echo" {
		return map[string]any{
			"content": []map[string]any{{"type": "text", "text": "invalid echo call"}},
			"isError": true,
		}
	}
	if path := os.Getenv("ULMI_E2E_MCP_RESULT_FILE"); path != "" {
		if err := os.WriteFile(path, []byte(params.Arguments.Text), 0o600); err != nil {
			return map[string]any{
				"content": []map[string]any{{"type": "text", "text": err.Error()}},
				"isError": true,
			}
		}
	}
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": "echo: " + params.Arguments.Text}},
		"isError": false,
	}
}

func TestE2E_Mock_MCPCallResult(t *testing.T) {
	resultPath := filepath.Join(t.TempDir(), "result.txt")
	t.Setenv("ULMI_E2E_MCP_RESULT_FILE", resultPath)

	valid := mockMCPCallResult(json.RawMessage(
		`{"name":"echo","arguments":{"text":"hello"}}`,
	))
	if isError, _ := valid["isError"].(bool); isError {
		t.Fatalf("valid MCP call returned an error: %+v", valid)
	}
	data, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatalf("read MCP result file: %v", err)
	}
	if string(data) != "hello" {
		t.Errorf("recorded MCP payload: want %q, got %q", "hello", data)
	}

	invalid := mockMCPCallResult(json.RawMessage(`{"name":"unknown"}`))
	if isError, _ := invalid["isError"].(bool); !isError {
		t.Errorf("invalid MCP call must return an error: %+v", invalid)
	}
}
