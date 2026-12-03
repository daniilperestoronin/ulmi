package tui

import (
	"errors"
	"os"
	"strings"
	"testing"
)

func TestHandleMCPActionDone_ReconnectError(t *testing.T) {
	t.Parallel()
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	got := handleMCPActionDone(app, mcpActionDoneMsg{
		Server: "s",
		Action: "reconnect",
		Err:    errors.New("close boom"),
	})
	a, ok := got.(App)
	if !ok {
		t.Fatalf("got %T, want App", got)
	}
	msgs := a.chat.Messages()
	var body string
	for _, m := range msgs {
		body += m.Content
	}
	if !strings.Contains(body, "MCP reconnect") {
		t.Fatalf("chat missing reconnect error chrome: %+v", msgs)
	}
	if !strings.Contains(body, "close boom") {
		t.Fatalf("chat missing close error: %+v", msgs)
	}
}

func TestMCPReconnect_UsesAppContext(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read leftover dir: %v", err)
	}
	found := false
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if strings.Contains(string(data), "mgr.Reconnect(a.Context(), server)") {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("handleMCPReconnect must pass a.Context(), not nil")
	}
}

func TestChrome_TaskmgrCallsUseAppContext(t *testing.T) {
	t.Parallel()
	files := []string{"update_tasks.go", "app_options.go"}
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		text := string(data)
		for _, bad := range []string{
			"Enqueue(nil,",
			"Abort(nil,",
			"Cancel(nil,",
			"Steer(nil,",
			"SyncSession(nil,",
			"CreateShellParent(nil,",
		} {
			if strings.Contains(text, bad) {
				t.Errorf("%s must not pass nil ctx to taskmgr (%s)", name, bad)
			}
		}
	}
}
