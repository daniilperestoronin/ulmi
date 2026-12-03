package sess

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

// ListLimit is the maximum number of sessions loaded into the picker.
const ListLimit = 200

// Persist writes sess to the store. ctx is passed to Store.Save unchanged so
// callers that compare context identity (fork) keep working. session_saved is
// logged after a successful write; prompt text is not included.
func (s *Runtime) Persist(ctx context.Context, sess *session.Session) error {
	if s == nil || s.Store == nil || sess == nil {
		return nil
	}
	if err := s.Store.Save(ctx, sess); err != nil {
		return err
	}
	logSessionSaved(ctx, sess)
	return nil
}

func logSessionSaved(ctx context.Context, sess *session.Session) {
	if sess != nil && sess.ID != "" {
		ctx = logger.WithAttrs(ctx, slog.String(logger.AttrSessionID, sess.ID))
	}
	if sess != nil && sess.Model != "" {
		ctx = logger.WithAttrs(ctx, slog.String(logger.AttrModel, sess.Model))
	}
	slog.InfoContext(ctx, logger.EventSessionSaved)
}

// ListCmd loads the session index. Nil when no store is configured.
func (s *Runtime) ListCmd(ctx context.Context) tea.Cmd {
	if s == nil || s.Store == nil {
		return nil
	}
	store := s.Store
	return func() tea.Msg {
		sessions, err := store.List(ctx, session.ListOptions{Limit: ListLimit})
		if err != nil {
			return LoadedMsg{Err: err}
		}
		return ListMsg{Sessions: sessions}
	}
}

// LoadCmd fetches one session by id. Nil when no store is configured.
func (s *Runtime) LoadCmd(ctx context.Context, id string) tea.Cmd {
	if s == nil || s.Store == nil {
		return nil
	}
	store := s.Store
	return func() tea.Msg {
		sess, err := store.Load(ctx, id)
		if err != nil {
			return LoadedMsg{Err: err}
		}
		return LoadedMsg{Session: sess}
	}
}

// ExportCmd writes a Markdown transcript of the current session.
func (s *Runtime) ExportCmd(model, agent string, cost float64) tea.Cmd {
	if s == nil {
		return nil
	}
	name, data := s.ExportPayload(model, agent, cost)
	return func() tea.Msg {
		if err := os.WriteFile(name, data, 0o644); err != nil {
			return ExportDoneMsg{Err: err}
		}
		return ExportDoneMsg{Path: name}
	}
}

// ExportPayload snapshots the conversation and returns a filename plus Markdown.
func (s *Runtime) ExportPayload(model, agent string, cost float64) (name string, data []byte) {
	sess := s.BuildForPersist(model, agent, cost)
	name = fmt.Sprintf("ulmi-%s.md", time.Now().Format("20060102-150405"))
	return name, session.ExportMarkdown(sess)
}

// Fork snapshots the current conversation, persists it, and returns a cloned
// session (also persisted when a store is configured). Save uses ctx as-is.
func (s *Runtime) Fork(ctx context.Context, model, agent string, cost float64) (*session.Session, error) {
	src := s.BuildForPersist(model, agent, cost)
	if err := s.Persist(ctx, src); err != nil {
		return nil, fmt.Errorf("save source session: %w", err)
	}
	forked := session.Fork(src, "")
	if err := s.Persist(ctx, forked); err != nil {
		return nil, fmt.Errorf("save forked session: %w", err)
	}
	return forked, nil
}
