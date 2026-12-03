package sess

import (
	"context"

	"github.com/daniilperestoronin/ulmi/internal/mention"
)

// Or returns primary when non-nil, otherwise fallback.
func Or(primary, fallback context.Context) context.Context {
	if primary != nil {
		return primary
	}
	return fallback
}

// PrepareSend assigns a session id/title and expands @-mentions for the provider.
func (s *Runtime) PrepareSend(ctx context.Context, display, prompt string, resolver *mention.Resolver) (content string, newID bool) {
	newID = s.EnsureID()
	s.EnsureTitle(display)
	return ExpandMentions(ctx, resolver, prompt), newID
}

// TurnAccForLog is the usage accumulator to log at stream end.
func (s *Runtime) TurnAccForLog(usageFinished bool) Accumulator {
	if s == nil {
		return Accumulator{}
	}
	if usageFinished {
		return s.Stats.LastTurn
	}
	return s.Stats.TurnAcc
}

// CountTools folds n tool calls into session and in-progress turn counters.
func (s *Runtime) CountTools(n int) {
	if s == nil {
		return
	}
	s.Stats.ToolCallCount += n
	s.Stats.TurnAcc.NTools += n
}
