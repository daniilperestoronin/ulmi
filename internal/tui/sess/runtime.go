package sess

import (
	"context"
	"log/slog"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/session"
)

// Runtime holds conversation history, identity, stats, and persist state.
// App holds *Runtime (never nil after New). Mutate fields through the
// pointer; do not replace a.sess. Persist (save, load, list, export, fork
// I/O, compact) lives here. Chat rebuild stays in chatrebuild.go: a reaction
// to history change, not persist.
type Runtime struct {
	History           []llm.Message
	ID                string
	Title             string
	Goal              string
	Stats             Stats
	ModelInfo         llm.ModelInfo
	AutoCompactTokens int
	Store             session.Store
}

// New returns an empty Runtime. App holds the pointer for the process lifetime.
func New() *Runtime {
	return &Runtime{}
}

// EnsureID assigns a session id when empty and reports whether one was created.
func (s *Runtime) EnsureID() bool {
	if s == nil || s.ID != "" {
		return false
	}
	s.ID = session.NewID()
	return true
}

// EnsureTitle sets Title from text when the session has none yet.
func (s *Runtime) EnsureTitle(text string) {
	if s == nil || s.Title != "" {
		return
	}
	s.Title = TitleFromText(text)
}

// Append adds a history message (nil-safe).
func (s *Runtime) Append(msg llm.Message) {
	if s == nil {
		return
	}
	s.History = append(s.History, msg)
}

// AppendUser appends a user-role history message.
func (s *Runtime) AppendUser(content string) {
	s.Append(llm.Message{Role: llm.RoleUser, Content: content})
}

// AppendAssistant appends an assistant-role history message with tool calls.
func (s *Runtime) AppendAssistant(content string, calls []llm.ToolCall) {
	s.Append(llm.Message{Role: llm.RoleAssistant, Content: content, ToolCalls: calls})
}

// ResetKeepingSystem clears identity and stats for /new, keeping a leading
// system message when present.
func (s *Runtime) ResetKeepingSystem() {
	if s == nil {
		return
	}
	if len(s.History) > 0 && s.History[0].Role == llm.RoleSystem {
		s.History = s.History[:1]
	} else {
		s.History = nil
	}
	s.Stats.Reset()
	s.ID = ""
	s.Title = ""
	s.Goal = ""
}

// LoadFrom replaces identity, history, and stats from a persisted session.
// Goals stay in-memory for the live session only.
func (s *Runtime) LoadFrom(sess *session.Session) {
	if s == nil || sess == nil {
		return
	}
	s.ID = sess.ID
	s.Title = sess.Title
	s.Goal = ""
	s.History = append([]llm.Message(nil), sess.Messages...)
	s.Stats.LoadFrom(sess)
}

// ApplySystem replaces leading system messages with base and optional dynamic
// trailer (mode / goal / skills).
func (s *Runtime) ApplySystem(base, dyn string) {
	if s == nil {
		return
	}
	s.History = ReplaceLeadingSystem(s.History, base, dyn)
}

// SessionValue snapshots the conversation without assigning a missing ID.
func (s *Runtime) SessionValue(model, agent string, cost float64) *session.Session {
	title := s.Title
	if title == "" {
		title = (&session.Session{Messages: s.History}).GenerateTitle()
	}
	return &session.Session{
		ID:               s.ID,
		Title:            title,
		Model:            model,
		Agent:            agent,
		Messages:         append([]llm.Message{}, s.History...),
		InputTokens:      s.Stats.InputTokens,
		OutputTokens:     s.Stats.OutputTokens,
		CacheReadTokens:  s.Stats.CacheReadTokens,
		CacheWriteTokens: s.Stats.CacheWriteTokens,
		ToolCalls:        s.Stats.ToolCallCount,
		Cost:             cost,
		Turns:            append([]session.TurnRecord{}, s.Stats.Turns...),
	}
}

// BuildForPersist assigns an ID and title if missing, then snapshots.
func (s *Runtime) BuildForPersist(model, agent string, cost float64) *session.Session {
	if s.ID == "" {
		s.ID = session.NewID()
	}
	sess := s.SessionValue(model, agent, cost)
	s.Title = sess.Title
	return sess
}

// CanFork reports whether history has a non-system message worth cloning.
func (s *Runtime) CanFork() bool {
	return HasForkableHistory(s.History)
}

// SaveCmd persists the current session and logs session_saved on success.
// Nil when there is no store, no id, or no history.
func (s *Runtime) SaveCmd(ctx context.Context, model, agent string, cost float64) tea.Cmd {
	if s == nil || s.Store == nil || s.ID == "" || len(s.History) == 0 {
		return nil
	}
	sess := s.SessionValue(model, agent, cost)
	return func() tea.Msg {
		if err := s.Persist(ctx, sess); err != nil {
			return SavedMsg{Err: err}
		}
		return SavedMsg{}
	}
}

// CompactCmd summarises history via session.Compact. keepRecent of 0 uses the
// compact default; pass autoCompactKeepRecent for the auto-compact path.
func (s *Runtime) CompactCmd(ctx context.Context, provider llm.Provider, model string, keepRecent int) tea.Cmd {
	if s == nil || len(s.History) == 0 {
		return nil
	}
	history := append([]llm.Message(nil), s.History...)
	ctx = s.WithLogIdentity(ctx, model)
	return func() tea.Msg {
		var (
			result *session.CompactResult
			err    error
		)
		if keepRecent > 0 {
			result, err = session.Compact(ctx, provider, model, history, session.WithKeepRecent(keepRecent))
		} else {
			result, err = session.Compact(ctx, provider, model, history)
		}
		if err != nil {
			return CompactDoneMsg{Err: err}
		}
		return CompactDoneMsg{History: result.History, Summary: result.Summary}
	}
}

// WithLogIdentity mixes session_id and model onto ctx for slog records.
func (s *Runtime) WithLogIdentity(ctx context.Context, model string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	var attrs []slog.Attr
	if s != nil && s.ID != "" {
		attrs = append(attrs, slog.String(logger.AttrSessionID, s.ID))
	}
	if model != "" {
		attrs = append(attrs, slog.String(logger.AttrModel, model))
	}
	if len(attrs) == 0 {
		return ctx
	}
	return logger.WithAttrs(ctx, attrs...)
}
