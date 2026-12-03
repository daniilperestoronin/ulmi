package session_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

func openTestSQLite(t *testing.T) session.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sessions.db")
	store, err := session.OpenContext(t.Context(), config.SessionsConfig{Storage: "sqlite", Path: path})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestSubtaskStore_SaveLoadList(t *testing.T) {
	store := openTestSQLite(t)
	stStore := session.AsSubtaskStore(store)
	if stStore == nil {
		t.Fatal("expected sqlite subtask store")
	}

	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	st := &session.Subtask{
		ID:          "sub-1",
		Description: "audit handlers",
		Agent:       "explore",
		Model:       "openai/gpt-4.1-mini",
		Prompt:      "find handlers",
		Status:      "done",
		Background:  true,
		StartedAt:   now,
		FinishedAt:  now,
		Result:      "found 3",
		ParentID:    "parent-session",
		ParentJobID: "parent-job",
		Depth:       2,
	}

	if err := stStore.SaveSubtask(ctx, st); err != nil {
		t.Fatalf("SaveSubtask: %v", err)
	}

	loaded, err := stStore.LoadSubtask(ctx, "sub-1")
	if err != nil {
		t.Fatalf("LoadSubtask: %v", err)
	}
	if loaded.Agent != "explore" {
		t.Errorf("agent = %q", loaded.Agent)
	}
	if loaded.Result != "found 3" {
		t.Errorf("result = %q", loaded.Result)
	}
	if !loaded.Background {
		t.Error("expected background=true")
	}
	if loaded.ParentJobID != "parent-job" {
		t.Errorf("ParentJobID = %q", loaded.ParentJobID)
	}
	if loaded.Depth != 2 {
		t.Errorf("Depth = %d, want 2", loaded.Depth)
	}

	list, err := stStore.ListSubtasks(ctx, "parent-session")
	if err != nil {
		t.Fatalf("ListSubtasks: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("ListSubtasks len = %d, want 1", len(list))
	}

	all, err := stStore.ListAllSubtasks(ctx)
	if err != nil {
		t.Fatalf("ListAllSubtasks: %v", err)
	}
	if len(all) < 1 {
		t.Fatal("ListAllSubtasks empty")
	}
}

func TestSubtaskStore_Update(t *testing.T) {
	store := openTestSQLite(t)
	stStore := session.AsSubtaskStore(store)
	ctx := context.Background()

	st := &session.Subtask{
		ID:     "sub-2",
		Agent:  "implementer",
		Status: "running",
		Prompt: "implement",
	}
	if err := stStore.SaveSubtask(ctx, st); err != nil {
		t.Fatalf("SaveSubtask: %v", err)
	}

	st.Status = "done"
	st.Result = "shipped"
	if err := stStore.SaveSubtask(ctx, st); err != nil {
		t.Fatalf("SaveSubtask update: %v", err)
	}

	loaded, err := stStore.LoadSubtask(ctx, "sub-2")
	if err != nil {
		t.Fatalf("LoadSubtask: %v", err)
	}
	if loaded.Status != "done" || loaded.Result != "shipped" {
		t.Errorf("got status=%q result=%q", loaded.Status, loaded.Result)
	}
}
