package tui

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

func TestSessionRuntime_Persist_LogsSessionSaved(t *testing.T) {
	buf := captureSlogJSON(t)
	store := &memStore{}
	s := &SessionRuntime{
		ID:      "sid-log",
		History: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
		Store:   store,
	}
	sess := s.SessionValue("m", "build", 0)
	if err := s.Persist(t.Context(), sess); err != nil {
		t.Fatal(err)
	}
	rec := findLog(t, slogRecords(t, buf), "session_saved")
	if rec[logger.AttrSessionID] != "sid-log" {
		t.Errorf("session_id = %v", rec[logger.AttrSessionID])
	}
	if rec[logger.AttrModel] != "m" {
		t.Errorf("model = %v", rec[logger.AttrModel])
	}
	if rec["msg"] != "session_saved" {
		t.Fatalf("msg = %v", rec["msg"])
	}
}

func TestSessionRuntime_ExportPayload_ContainsHistory(t *testing.T) {
	t.Parallel()

	s := &SessionRuntime{
		Title:   "export-me",
		History: []llm.Message{{Role: llm.RoleUser, Content: "hello export"}},
	}
	name, data := s.ExportPayload("mock/model", "build", 0)
	if !strings.HasPrefix(name, "ulmi-") || !strings.HasSuffix(name, ".md") {
		t.Fatalf("filename = %q", name)
	}
	body := string(data)
	if !strings.Contains(body, "export-me") || !strings.Contains(body, "hello export") {
		t.Fatalf("markdown missing title or body:\n%s", body)
	}
	if s.ID == "" {
		t.Fatal("ExportPayload must assign an id via BuildForPersist")
	}
}

func TestSessionRuntime_Fork_SavesSourceAndClone(t *testing.T) {
	store := &memStore{}
	s := &SessionRuntime{
		ID:      "src",
		Title:   "src",
		History: []llm.Message{{Role: llm.RoleUser, Content: "hello"}},
		Store:   store,
	}
	ctx := t.Context()
	forked, err := s.Fork(ctx, "m", "build", 0)
	if err != nil {
		t.Fatal(err)
	}
	if forked == nil || forked.ID == "" || forked.ID == "src" {
		t.Fatalf("forked = %+v", forked)
	}
	if !strings.Contains(forked.Title, "Fork") {
		t.Fatalf("title = %q", forked.Title)
	}
	if len(store.saved) != 2 {
		t.Fatalf("saves = %d, want 2", len(store.saved))
	}
	if store.saved[0].ID != "src" || store.saved[1].ID != forked.ID {
		t.Fatalf("saved ids = %q, %q", store.saved[0].ID, store.saved[1].ID)
	}
	for i, got := range store.ctxs {
		if got != ctx {
			t.Errorf("save[%d] context is not the caller context", i)
		}
	}
}

func TestSessionRuntime_ListCmdAndLoadCmd(t *testing.T) {
	t.Parallel()

	listed := []*session.Session{{ID: "a", Title: "one"}}
	loaded := &session.Session{ID: "a", Title: "one", Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}}}
	store := &memStore{listed: listed, loaded: loaded}
	s := &SessionRuntime{Store: store}

	listMsg := s.ListCmd(t.Context())()
	gotList, ok := listMsg.(sessionsLoadedMsg)
	if !ok || len(gotList.Sessions) != 1 || gotList.Sessions[0].ID != "a" {
		t.Fatalf("list = %#v", listMsg)
	}

	loadMsg := s.LoadCmd(t.Context(), "a")()
	gotLoad, ok := loadMsg.(sessionLoadedMsg)
	if !ok || gotLoad.Err != nil || gotLoad.Session == nil || gotLoad.Session.ID != "a" {
		t.Fatalf("load = %#v", loadMsg)
	}

	empty := &SessionRuntime{}
	if empty.ListCmd(t.Context()) != nil || empty.LoadCmd(t.Context(), "a") != nil {
		t.Fatal("nil store must not list or load")
	}
}
