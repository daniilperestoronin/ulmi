//go:build e2e && !windows

package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTUI_Mock_MCPInvocation(t *testing.T) {
	dir := t.TempDir()
	resultPath := filepath.Join(dir, "mcp-result.txt")
	const payload = "hello from TUI"

	args, err := json.Marshal(map[string]string{"text": payload})
	if err != nil {
		t.Fatalf("marshal MCP arguments: %v", err)
	}
	srv := startMockOpenAI(t, []mockResponse{
		{ToolCalls: []mockToolCall{{
			ID:       "call-mcp-echo",
			Function: "mcp__mock__echo",
			Args:     string(args),
		}}},
		{Content: "MCP_COMPLETE"},
	})

	executable, err := os.Executable()
	if err != nil {
		t.Fatalf("resolve E2E test executable: %v", err)
	}
	cfgPath := mockConfig(t, dir, srv.URL)
	appendConfig(t, cfgPath, fmt.Sprintf(`mcp:
  mock:
    type: local
    command: [%q, "-test.run=^$"]
    enabled: true
    environment:
      ULMI_E2E_MCP_SERVER: "1"
      ULMI_E2E_MCP_RESULT_FILE: %q
    permissions:
      echo: allow
`, executable, resultPath))

	env := append(isolatedStateEnv(t), "ULMI_CONFIG="+cfgPath)
	const model = "openai/gpt-4o-mock"
	session, cleanup := startTUISession(t, env, "--model", model, "--agent", "build")
	defer cleanup()

	if !session.waitForText(t, model, 10*time.Second) {
		t.Fatalf("TUI did not render model name %q within 10 s", model)
	}
	session.send("Call the configured MCP echo tool.")
	time.Sleep(200 * time.Millisecond)
	session.send("\r")

	if !waitForFileContent(resultPath, payload, 30*time.Second) {
		data, readErr := os.ReadFile(resultPath)
		t.Fatalf("MCP tool did not record payload: content=%q error=%v\nTUI output:\n%s",
			data, readErr, stripANSI(session.output()))
	}
	if !session.waitForText(t, "MCP_COMPLETE", 10*time.Second) {
		t.Error("final model response did not appear after MCP invocation")
	}
}
