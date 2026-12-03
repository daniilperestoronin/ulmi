package cli_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/cli"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

type headlessRequest struct {
	Model    string `json:"model"`
	Messages []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
	Tools []struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	} `json:"tools"`
}

type headlessResponse struct {
	SessionID    string `json:"session_id"`
	Content      string `json:"content"`
	InputTokens  int    `json:"input_tokens"`
	OutputTokens int    `json:"output_tokens"`
}

func setupHeadless(t *testing.T, policy string, handler http.HandlerFunc) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	path := filepath.Join(dir, "config.yaml")
	db := filepath.Join(dir, "sessions.db")
	cfg := fmt.Sprintf("model: openai/test\nproviders:\n  openai:\n    api_key: test\n    base_url: %s\nsessions:\n  path: %s\n%s", srv.URL, db, policy)
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ULMI_CONFIG", path)
	return db
}

func executeHeadless(t *testing.T, args ...string) (headlessResponse, error) {
	t.Helper()
	cmd := cli.NewRootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs(append([]string{"--trust-project", "run", "--format", "json"}, args...))
	err := cmd.ExecuteContext(t.Context())
	var result headlessResponse
	if err == nil {
		if err := json.Unmarshal(out.Bytes(), &result); err != nil {
			t.Fatalf("decode response %q: %v", out.String(), err)
		}
	}
	return result, err
}

func replyHeadless(t *testing.T, w http.ResponseWriter, content string, write bool) {
	t.Helper()
	message := map[string]any{"role": "assistant", "content": content}
	if write {
		message["tool_calls"] = []any{map[string]any{"id": "write-1", "type": "function", "function": map[string]any{
			"name": "write", "arguments": `{"path":"result.txt","content":"written by tool"}`,
		}}}
	}
	response := map[string]any{"model": "test", "choices": []any{map[string]any{"message": message, "finish_reason": "stop"}},
		"usage": map[string]int{"prompt_tokens": 3, "completion_tokens": 2}}
	if err := json.NewEncoder(w).Encode(response); err != nil {
		t.Error(err)
	}
}

func decodeHeadless(t *testing.T, r *http.Request) headlessRequest {
	t.Helper()
	var req headlessRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		t.Error(err)
	}
	return req
}

func TestRunCmd_AgentLoop_WritesAndResumes(t *testing.T) {
	var calls atomic.Int32
	requests := make(chan headlessRequest, 4)
	setupHeadless(t, "permissions:\n  tools:\n    write: allow\n", func(w http.ResponseWriter, r *http.Request) {
		requests <- decodeHeadless(t, r)
		replyHeadless(t, w, "finished\x01", calls.Add(1) == 1)
	})
	result, err := executeHeadless(t, "create the file")
	if err != nil {
		t.Fatal(err)
	}
	if result.SessionID == "" || result.InputTokens != 6 || result.OutputTokens != 4 || result.Content != "finished\x01" {
		t.Fatalf("result: %+v", result)
	}
	data, err := os.ReadFile("result.txt")
	if err != nil || string(data) != "written by tool" {
		t.Fatalf("file=%q err=%v", data, err)
	}
	<-requests
	second := <-requests
	if last := second.Messages[len(second.Messages)-1]; last.Role != "tool" {
		t.Fatalf("missing tool response: %+v", second)
	}
	resumed, err := executeHeadless(t, "--session", result.SessionID, "what did you do?")
	if err != nil {
		t.Fatal(err)
	}
	if resumed.SessionID != result.SessionID {
		t.Fatal("resume created a new session")
	}
	req := <-requests
	if !hasRunMessage(req, "user", "create the file") || !hasRunMessage(req, "user", "what did you do?") {
		t.Fatalf("resume lost history: %+v", req.Messages)
	}
	continued, err := executeHeadless(t, "--continue", "continue")
	if err != nil || continued.SessionID != result.SessionID {
		t.Fatalf("continue=%+v err=%v", continued, err)
	}
}

func hasRunMessage(req headlessRequest, role, content string) bool {
	for _, msg := range req.Messages {
		if msg.Role == role && msg.Content == content {
			return true
		}
	}
	return false
}

func TestRunCmd_AgentLoop_DeniesUnapprovedWrite(t *testing.T) {
	var calls atomic.Int32
	requests := make(chan headlessRequest, 2)
	setupHeadless(t, "", func(w http.ResponseWriter, r *http.Request) {
		requests <- decodeHeadless(t, r)
		replyHeadless(t, w, "denied", calls.Add(1) == 1)
	})
	if _, err := executeHeadless(t, "write a file"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat("result.txt"); !os.IsNotExist(err) {
		t.Fatalf("unapproved write: %v", err)
	}
	<-requests
	req := <-requests
	if last := req.Messages[len(req.Messages)-1]; last.Role != "tool" || !strings.Contains(last.Content, "permission denied") {
		t.Fatalf("missing denial: %+v", last)
	}
}

func TestRunCmd_Resume_ExplicitProfileReplacesSystemAndModel(t *testing.T) {
	requests := make(chan headlessRequest, 2)
	setupHeadless(t, "permissions:\n  tools:\n    write: allow\n", func(w http.ResponseWriter, r *http.Request) {
		requests <- decodeHeadless(t, r)
		replyHeadless(t, w, "ok", false)
	})
	result, err := executeHeadless(t, "initial")
	if err != nil {
		t.Fatal(err)
	}
	<-requests
	if _, err = executeHeadless(t, "--session", result.SessionID, "--agent", "plan", "--model", "openai/override", "plan it"); err != nil {
		t.Fatal(err)
	}
	req := <-requests
	if req.Model != "override" {
		t.Fatalf("model=%q", req.Model)
	}
	systems := 0
	for _, msg := range req.Messages {
		if msg.Role == "system" {
			systems++
			if !strings.Contains(msg.Content, "**plan**") {
				t.Fatalf("stale system: %q", msg.Content)
			}
		}
	}
	if systems != 1 {
		t.Fatalf("system messages=%d", systems)
	}
	for _, tool := range req.Tools {
		if tool.Function.Name == "write" || tool.Function.Name == "bash" {
			t.Fatalf("mutating tool in plan: %s", tool.Function.Name)
		}
	}
}

func TestRunCmd_ProviderFailure_PersistsToolHistory(t *testing.T) {
	var calls atomic.Int32
	db := setupHeadless(t, "permissions:\n  tools:\n    write: allow\n", func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			replyHeadless(t, w, "", true)
			return
		}
		http.Error(w, "provider failed", http.StatusBadRequest)
	})
	if _, err := executeHeadless(t, "create file then fail"); err == nil {
		t.Fatal("expected provider error")
	}
	store, err := session.OpenContext(t.Context(), config.SessionsConfig{Path: db})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	}()
	sessions, err := store.List(t.Context(), session.ListOptions{})
	if err != nil || len(sessions) != 1 {
		t.Fatalf("sessions=%v err=%v", sessions, err)
	}
	saved, err := store.Load(t.Context(), sessions[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ToolCalls != 1 || saved.Messages[len(saved.Messages)-1].Role != llm.RoleTool {
		t.Fatalf("lost tool history: %+v", saved)
	}
}

func TestRunCmd_InvalidOptions_FailBeforeInference(t *testing.T) {
	setupHeadless(t, "", func(_ http.ResponseWriter, _ *http.Request) { t.Error("unexpected inference") })
	for _, args := range [][]string{
		{"--agent", "missing", "hello"}, {"--continue", "hello"}, {"--session", "missing", "hello"},
		{"--session", "missing", "--continue", "hello"}, {"--format", "invalid", "hello"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			if _, err := executeHeadless(t, args...); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func replyHeadlessTool(t *testing.T, w http.ResponseWriter, name, args string) {
	t.Helper()
	response := map[string]any{"model": "test", "choices": []any{map[string]any{
		"message": map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{
			"id": "call-1", "type": "function", "function": map[string]string{"name": name, "arguments": args},
		}}}, "finish_reason": "tool_calls",
	}}}
	if err := json.NewEncoder(w).Encode(response); err != nil {
		t.Error(err)
	}
}

func TestRunCmd_AgentLoop_ExplicitShellAllow(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("bash tool requires /bin/sh")
	}
	var calls atomic.Int32
	setupHeadless(t, "permissions:\n  tools:\n    bash: allow\n", func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			replyHeadlessTool(t, w, "bash", `{"command":"printf headless > shell.txt"}`)
			return
		}
		replyHeadless(t, w, "ok", false)
	})
	if _, err := executeHeadless(t, "run shell"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("shell.txt")
	if err != nil || string(data) != "headless" {
		t.Fatalf("shell output=%q err=%v", data, err)
	}
}

func TestRunCmd_AgentLoop_BatchReadChecksEachPath(t *testing.T) {
	var calls atomic.Int32
	requests := make(chan headlessRequest, 2)
	setupHeadless(t, "permissions:\n  rules:\n    - pattern: '*.secret'\n      tools:\n        read: deny\n", func(w http.ResponseWriter, r *http.Request) {
		requests <- decodeHeadless(t, r)
		if calls.Add(1) == 1 {
			replyHeadlessTool(t, w, "read", `{"paths":[{"path":"safe.txt"},{"path":"private.secret"}]}`)
			return
		}
		replyHeadless(t, w, "ok", false)
	})
	for name, content := range map[string]string{"safe.txt": "safe", "private.secret": "do not disclose"} {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := executeHeadless(t, "read both files"); err != nil {
		t.Fatal(err)
	}
	<-requests
	req := <-requests
	last := req.Messages[len(req.Messages)-1]
	if !strings.Contains(last.Content, "permission denied") || strings.Contains(last.Content, "do not disclose") {
		t.Fatalf("batch bypassed policy: %+v", last)
	}
}

func TestRunCmd_AgentProfile_CustomAndBuiltinResume(t *testing.T) {
	requests := make(chan headlessRequest, 3)
	setupHeadless(t, "", func(w http.ResponseWriter, r *http.Request) {
		requests <- decodeHeadless(t, r)
		replyHeadless(t, w, "ok", false)
	})
	if err := os.MkdirAll(".ulmi/agents", 0o700); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: reviewer\nmodel: openai/reviewer-model\ntools: [read]\n---\nCustom reviewer instructions.\n"
	if err := os.WriteFile(".ulmi/agents/reviewer.md", []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := executeHeadless(t, "default build")
	if err != nil {
		t.Fatal(err)
	}
	<-requests
	if _, err := executeHeadless(t, "--session", result.SessionID, "resume build"); err != nil {
		t.Fatal(err)
	}
	<-requests
	if _, err := executeHeadless(t, "--agent", "reviewer", "review"); err != nil {
		t.Fatal(err)
	}
	req := <-requests
	if req.Model != "reviewer-model" || len(req.Tools) != 1 || req.Tools[0].Function.Name != "read" {
		t.Fatalf("profile ignored: %+v", req)
	}
	if !strings.Contains(req.Messages[0].Content, "Custom reviewer instructions.") {
		t.Fatalf("missing custom prompt: %+v", req.Messages)
	}
}
