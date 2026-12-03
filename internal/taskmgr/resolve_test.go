package taskmgr_test

import (
	"context"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

type resolveStore struct {
	items []*session.Subtask
}

func (s *resolveStore) SaveSubtask(_ context.Context, st *session.Subtask) error {
	s.items = append(s.items, st)
	return nil
}
func (s *resolveStore) LoadSubtask(_ context.Context, id string) (*session.Subtask, error) {
	for _, it := range s.items {
		if it.ID == id {
			return it, nil
		}
	}
	return nil, session.ErrNotFound
}
func (s *resolveStore) ListSubtasks(_ context.Context, parentID string) ([]*session.Subtask, error) {
	var out []*session.Subtask
	for _, it := range s.items {
		if it.ParentID == parentID {
			out = append(out, it)
		}
	}
	return out, nil
}
func (s *resolveStore) ListAllSubtasks(_ context.Context) ([]*session.Subtask, error) {
	return append([]*session.Subtask(nil), s.items...), nil
}

func TestManager_ResolveID_Prefix(t *testing.T) {
	mgr := taskmgr.New(nil)
	store := &resolveStore{items: []*session.Subtask{{
		ID: "abcdef12-9999", Agent: "explore", Status: "done", ParentID: "sess-1",
	}}}
	mgr.SetSubtaskStore(store)

	job, err := mgr.ResolveID(context.Background(), "abcdef12")
	if err != nil {
		t.Fatalf("ResolveID: %v", err)
	}
	if job.Agent != "explore" {
		t.Fatalf("agent = %q", job.Agent)
	}
}

func TestManager_ResolveID_Ambiguous(t *testing.T) {
	mgr := taskmgr.New(nil)
	store := &resolveStore{items: []*session.Subtask{
		{ID: "abcd1111", Status: "done"},
		{ID: "abcd2222", Status: "done"},
	}}
	mgr.SetSubtaskStore(store)
	if _, err := mgr.ResolveID(context.Background(), "abcd"); err == nil {
		t.Fatal("expected ambiguous error")
	}
}
