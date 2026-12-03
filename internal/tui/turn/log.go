package turn

import (
	"context"
	"log/slog"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
)

func (t *Turn) logTurnStart() {
	if t == nil || t.Stream == nil || t.Stream.Ctx == nil {
		return
	}
	logger.LogTurnStart(t.Stream.Ctx, "")
}

// NoteEndErr records the error that ended the turn for the turn_end log line.
func (t *Turn) NoteEndErr(err error) {
	if t == nil || err == nil || t.StartedAt.IsZero() {
		return
	}
	t.EndErr = err
}

// LogTurnEnd records turn_end. Callers pass usage fields; do not pass App.
func (t *Turn) LogTurnEnd(ctx context.Context, usage llm.Usage, cost float64, nTools int) {
	if t == nil || t.EndLogged || t.StartedAt.IsZero() || ctx == nil {
		return
	}
	t.EndLogged = true
	if t.ID != "" {
		ctx = logger.WithAttrs(ctx, slog.String(logger.AttrTurnID, t.ID))
	}
	logger.LogTurnEnd(ctx, logger.TurnEnd{
		DurationMS:   time.Since(t.StartedAt).Milliseconds(),
		InputTokens:  usage.InputTokens,
		OutputTokens: usage.OutputTokens,
		CacheRead:    usage.CacheReadTokens,
		CacheWrite:   usage.CacheWriteTokens,
		Cost:         cost,
		NTools:       nTools,
		Stop:         agent.TurnStop(t.EndErr),
		Err:          t.EndErr,
	})
}
