package logger

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
)

const turnIDBytes = 8

// NewTurnID returns an 8-byte hex identifier for one user turn (prompt plus
// its tool loop). crypto/rand failure leaves zeros, which is still unique
// enough for log correlation.
func NewTurnID() string {
	b := make([]byte, turnIDBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Stop values for TurnEnd.Stop.
const (
	StopOK      = "ok"
	StopError   = "error"
	StopCancel  = "cancel"
	StopLoopCap = "loop_cap"
)

// TurnEnd is the field set for EventTurnEnd. Stop is ok, error, cancel, or
// loop_cap; empty omits the key.
type TurnEnd struct {
	DurationMS   int64
	InputTokens  int
	OutputTokens int
	CacheRead    int
	CacheWrite   int
	Cost         float64
	NTools       int
	Stop         string
	Err          error
}

// LogTurnStart records EventTurnStart. agentName is omitted when empty.
func LogTurnStart(ctx context.Context, agentName string) {
	if ctx == nil {
		return
	}
	if agentName != "" {
		slog.InfoContext(ctx, EventTurnStart, "agent", agentName)
		return
	}
	slog.InfoContext(ctx, EventTurnStart)
}

// LogTurnEnd records EventTurnEnd with the shared duration/token/cost fields.
func LogTurnEnd(ctx context.Context, e TurnEnd) {
	if ctx == nil {
		return
	}
	args := []any{
		"duration_ms", e.DurationMS,
		"input_tokens", e.InputTokens,
		"output_tokens", e.OutputTokens,
		"cache_read", e.CacheRead,
		"cache_write", e.CacheWrite,
		"cost", e.Cost,
		"n_tools", e.NTools,
	}
	if e.Stop != "" {
		args = append(args, "stop", e.Stop)
	}
	if e.Err != nil {
		args = append(args, "err", e.Err)
	}
	slog.InfoContext(ctx, EventTurnEnd, args...)
}

// CompactInfo is the field set for EventCompact.
type CompactInfo struct {
	Removed        int
	TokensBefore   int
	TokensAfter    int
	BreakerTripped bool
}

// LogCompact records EventCompact after auto-compaction or a tripped breaker.
func LogCompact(ctx context.Context, info CompactInfo) {
	if ctx == nil {
		return
	}
	slog.InfoContext(ctx, EventCompact,
		"removed", info.Removed,
		"tokens_before", info.TokensBefore,
		"tokens_after", info.TokensAfter,
		"breaker_tripped", info.BreakerTripped,
	)
}
