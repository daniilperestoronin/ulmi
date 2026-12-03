package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/cli"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

func TestSessionCmd_ListExportDelete(t *testing.T) {
	store := sessionCommandStore(t)
	saved := &session.Session{Title: "Portable session", Model: "mock", Messages: []llm.Message{{Role: llm.RoleUser, Content: "hello"}}}
	if err := store.Save(t.Context(), saved); err != nil {
		t.Fatal(err)
	}
	out, err := persistenceCommand(t, "session", "list", "--search", "Portable", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var listed []session.Session
	if err := json.Unmarshal([]byte(out), &listed); err != nil || len(listed) != 1 || listed[0].ID != saved.ID {
		t.Fatalf("list = %q, err = %v", out, err)
	}
	out, err = persistenceCommand(t, "session", "list")
	if err != nil || !strings.Contains(out, saved.Title) || !strings.Contains(out, "MSGS") {
		t.Fatalf("table = %q, err = %v", out, err)
	}
	for _, format := range []string{"json", "markdown"} {
		t.Run(format, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "export."+format)
			_, err := persistenceCommand(t, "session", "export", saved.ID, "--format", format, "--output", path)
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil || !strings.Contains(string(data), "hello") || !strings.Contains(string(data), saved.Title) {
				t.Fatalf("export = %q, err = %v", data, err)
			}
		})
	}
	if _, err := persistenceCommand(t, "session", "delete", saved.ID); err != nil {
		t.Fatal(err)
	}
	out, err = persistenceCommand(t, "session", "list", "--json")
	if err != nil || strings.TrimSpace(out) != "[]" {
		t.Fatalf("list after delete = %q, err = %v", out, err)
	}
}

func TestTasksCmd_ListFilterAndExport(t *testing.T) {
	store := sessionCommandStore(t)
	subtasks := session.AsSubtaskStore(store)
	for _, id := range []string{"task-one", "task-two", "other-one"} {
		st := &session.Subtask{ID: id, ParentID: "parent-" + id, Agent: "explore", Status: "completed", Description: strings.Repeat("界", 45), Result: "result-" + id}
		if err := subtasks.SaveSubtask(t.Context(), st); err != nil {
			t.Fatal(err)
		}
	}
	out, err := persistenceCommand(t, "tasks", "list", "--session", "parent-task-one", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var listed []session.Subtask
	if err := json.Unmarshal([]byte(out), &listed); err != nil || len(listed) != 1 || listed[0].ID != "task-one" {
		t.Fatalf("filtered list = %q, err = %v", out, err)
	}
	out, err = persistenceCommand(t, "tasks", "list", "--limit", "1")
	if err != nil || len(strings.Split(strings.TrimSpace(out), "\n")) != 2 || !strings.Contains(out, "…") {
		t.Fatalf("limited table = %q, err = %v", out, err)
	}
	for _, command := range []string{"tasks", "session"} {
		t.Run(command, func(t *testing.T) {
			args := []string{command, "export", "--format", "json"}
			if command == "session" {
				args = append(args, "--subtask")
			}
			out, err := persistenceCommand(t, append(args, "OTHE")...)
			var exported session.Subtask
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(out), &exported); err != nil || exported.ID != "other-one" || exported.Result != "result-other-one" {
				t.Fatalf("export = %q, err = %v", out, err)
			}
		})
	}
	for _, tc := range []struct{ id, message string }{{"task", "ambiguous"}, {"missing", "not found"}, {"oth", "not found"}} {
		t.Run(tc.id, func(t *testing.T) {
			if _, err := persistenceCommand(t, "tasks", "export", tc.id); err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("export %s error = %v", tc.id, err)
			}
		})
	}
}

func sessionCommandStore(t *testing.T) session.Store {
	t.Helper()
	path := isolateSessionStore(t)
	store, err := session.OpenContext(t.Context(), config.SessionsConfig{Storage: "sqlite", Path: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return store
}

func persistenceCommand(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	cmd := cli.NewRootCmd()
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(append([]string{"--trust-project"}, args...))
	err := cmd.ExecuteContext(t.Context())
	return out.String(), err
}
