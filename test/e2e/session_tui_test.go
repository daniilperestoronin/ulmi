//go:build e2e && !windows

package e2e

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTUI_Mock_SessionPersistListExport(t *testing.T) {
	dir := t.TempDir()
	srv := startMockOpenAI(t, []mockResponse{{Content: "SESSION_COMPLETE"}})
	cfgPath := mockConfig(t, dir, srv.URL)
	sessionsPath := filepath.Join(dir, "sessions.db")
	appendConfig(t, cfgPath, fmt.Sprintf("sessions:\n  path: %s\n", sessionsPath))

	env := append(isolatedStateEnv(t), "ULMI_CONFIG="+cfgPath)
	const model = "openai/gpt-4o-mock"
	session, cleanup := startTUISession(t, env, "--model", model, "--agent", "build")
	defer cleanup()

	if !session.waitForText(t, model, 10*time.Second) {
		t.Fatalf("TUI did not render model name %q within 10 s", model)
	}
	const prompt = "persist this unique E2E conversation"
	session.send(prompt)
	time.Sleep(200 * time.Millisecond)
	session.send("\r")
	if !session.waitForText(t, "SESSION_COMPLETE", 30*time.Second) {
		t.Fatal("mock response did not complete before session verification")
	}
	session.send("\x03")
	if err := session.waitForExit(5 * time.Second); err != nil {
		t.Fatalf("TUI did not exit cleanly: %v", err)
	}

	listOutput := ulmi(t, env, "session", "list", "--json")
	var listed []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
	}
	if err := json.Unmarshal([]byte(listOutput), &listed); err != nil {
		t.Fatalf("decode session list: %v\noutput: %s", err, listOutput)
	}
	if len(listed) != 1 {
		t.Fatalf("session count: want 1, got %d\noutput: %s", len(listed), listOutput)
	}
	if listed[0].ID == "" || !strings.Contains(listed[0].Title, "persist") {
		t.Errorf("unexpected persisted session metadata: %+v", listed[0])
	}

	exportOutput := ulmi(t, env, "session", "export", listed[0].ID, "--format", "json")
	var exported struct {
		ID       string `json:"id"`
		Messages []struct {
			Content string `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(exportOutput), &exported); err != nil {
		t.Fatalf("decode session export: %v\noutput: %s", err, exportOutput)
	}
	if exported.ID != listed[0].ID {
		t.Errorf("exported session ID: want %q, got %q", listed[0].ID, exported.ID)
	}
	contents := make([]string, 0, len(exported.Messages))
	for _, message := range exported.Messages {
		contents = append(contents, message.Content)
	}
	conversation := strings.Join(contents, "\n")
	for _, want := range []string{prompt, "SESSION_COMPLETE"} {
		if !strings.Contains(conversation, want) {
			t.Errorf("exported conversation missing %q: %s", want, conversation)
		}
	}
}
