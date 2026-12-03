package cli_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRunCmd_AgentLoop_DeniesActualMutationPaths(t *testing.T) {
	cases := []struct {
		name string
		tool string
		args map[string]any
	}{
		{"write filename", "write", map[string]any{"filename": "private.secret", "content": "changed"}},
		{"write file", "write", map[string]any{"file": "private.secret", "content": "changed"}},
		{"write file_path", "write", map[string]any{"path": "", "file_path": "private.secret", "content": "changed"}},
		{"edit filename", "edit", map[string]any{"filename": "private.secret", "old_string": "original", "new_string": "changed"}},
		{"patch header", "patch", map[string]any{"patch": "--- /dev/null\n+++ private.secret\n@@ -0,0 +1 @@\n+changed\n"}},
		{"patch multiple files", "patch", map[string]any{"patch": "--- /dev/null\n+++ safe.txt\n@@ -0,0 +1 @@\n+safe\n--- /dev/null\n+++ private.secret\n@@ -0,0 +1 @@\n+changed\n"}},
		{"patch override", "patch", map[string]any{"path": "private.secret", "patch": "--- /dev/null\n+++ safe.txt\n@@ -0,0 +1 @@\n+changed\n"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertRunDeniedMutation(t, tc.tool, tc.args)
		})
	}
}

func assertRunDeniedMutation(t *testing.T, name string, args map[string]any) {
	t.Helper()
	var calls atomic.Int32
	requests := make(chan headlessRequest, 3)
	policy := fmt.Sprintf("permissions:\n  tools:\n    %s: allow\n  rules:\n    - pattern: private.secret\n      tools:\n        %s: deny\n", name, name)
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	setupHeadless(t, policy, func(w http.ResponseWriter, r *http.Request) {
		requests <- decodeHeadless(t, r)
		call := calls.Add(1)
		if name == "edit" && call == 1 {
			replyHeadlessTool(t, w, "read", `{"path":"private.secret"}`)
			return
		}
		if call == 1 || (name == "edit" && call == 2) {
			replyHeadlessTool(t, w, name, string(raw))
			return
		}
		replyHeadless(t, w, "done", false)
	})
	if name == "edit" {
		if err := os.WriteFile("private.secret", []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := executeHeadless(t, "attempt the mutation"); err != nil {
		t.Fatal(err)
	}
	var last headlessRequest
	for range int(calls.Load()) {
		last = <-requests
	}
	result := last.Messages[len(last.Messages)-1]
	if result.Role != "tool" || !strings.Contains(result.Content, "permission denied") {
		t.Errorf("mutation was not denied: %+v", result)
	}
	data, err := os.ReadFile("private.secret")
	if name == "edit" {
		if err != nil || string(data) != "original" {
			t.Errorf("forbidden file changed: %q, err=%v", data, err)
		}
	} else if !os.IsNotExist(err) {
		t.Errorf("forbidden file created: %q, err=%v", data, err)
	}
	if _, err := os.Stat("safe.txt"); !os.IsNotExist(err) {
		t.Errorf("part of denied multi-file patch ran: %v", err)
	}
}
