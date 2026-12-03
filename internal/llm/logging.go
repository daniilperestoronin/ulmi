package llm

import (
	"context"
	"log/slog"
	"strings"
	"time"
)

// eventLLMRound is logger.EventLLMRound. llm cannot import logger (cycle
// through config); the pin test requires a constant, not a slog string literal.
const eventLLMRound = "llm_round"

// WithLogging wraps p with a provider that logs each completed round at INFO
// (`llm_round`) and request shape at DEBUG. Errors are also logged at ERROR.
// Place this outside NewRetryProvider so one llm_round covers all retries.
// When logPrompts is true, truncated user-message and response bodies are
// included on DEBUG records; otherwise only request shape is logged.
func WithLogging(p Provider, logPrompts bool) Provider {
	return &loggingProvider{inner: p, logPrompts: logPrompts}
}

type loggingProvider struct {
	inner      Provider
	logPrompts bool
}

// ID implements Provider.
func (l *loggingProvider) ID() string { return l.inner.ID() }

// SupportsTools implements Provider.
func (l *loggingProvider) SupportsTools() bool { return l.inner.SupportsTools() }

// Send logs the outgoing request, delegates to inner, and logs the round.
func (l *loggingProvider) Send(ctx context.Context, req *Request) (*Response, error) {
	logLLMRequest(ctx, l.inner.ID(), req, l.logPrompts)
	start := time.Now()
	ctx = attachRetryAttempts(ctx)
	resp, err := l.inner.Send(ctx, req)
	attempts := retryAttempts(ctx)
	if err != nil {
		logLLMRound(ctx, roundLog{
			Provider: l.inner.ID(),
			Model:    req.Model,
			Attempts: attempts,
			Dur:      time.Since(start),
			Err:      err,
		})
		slog.ErrorContext(ctx, "llm send failed",
			"provider", l.inner.ID(), "model", req.Model, "err", redactError(err))
		return nil, err
	}
	logLLMRound(ctx, roundLog{
		Provider:   l.inner.ID(),
		Model:      req.Model,
		StopReason: resp.StopReason,
		Usage:      resp.Usage,
		ToolCalls:  len(resp.ToolCalls),
		Attempts:   attempts,
		Dur:        time.Since(start),
	})
	logLLMResponse(ctx, roundLog{
		Provider:   l.inner.ID(),
		Model:      req.Model,
		StopReason: resp.StopReason,
		Usage:      resp.Usage,
		Content:    resp.Content,
		ToolCalls:  len(resp.ToolCalls),
		LogPrompts: l.logPrompts,
	})
	return resp, nil
}

// Stream logs the outgoing request, delegates to inner, and returns a
// loggingIterator that logs usage stats when the stream completes.
func (l *loggingProvider) Stream(ctx context.Context, req *Request) (StreamIterator, error) {
	logLLMRequest(ctx, l.inner.ID(), req, l.logPrompts)
	start := time.Now()
	ctx = attachRetryAttempts(ctx)
	iter, err := l.inner.Stream(ctx, req)
	if err != nil {
		logLLMRound(ctx, roundLog{
			Provider: l.inner.ID(),
			Model:    req.Model,
			Attempts: retryAttempts(ctx),
			Dur:      time.Since(start),
			Err:      err,
		})
		slog.ErrorContext(ctx, "llm stream failed",
			"provider", l.inner.ID(), "model", req.Model, "err", redactError(err))
		return nil, err
	}
	return &loggingIterator{
		inner:      iter,
		providerID: l.inner.ID(),
		model:      req.Model,
		logPrompts: l.logPrompts,
		started:    start,
		attempts:   retryAttempts(ctx),
	}, nil
}

// loggingIterator wraps a StreamIterator and logs usage when the stream ends.
type loggingIterator struct {
	inner      StreamIterator
	providerID string
	model      string
	logPrompts bool
	started    time.Time
	attempts   int
	preview    strings.Builder
}

// Next implements StreamIterator.
func (it *loggingIterator) Next(ctx context.Context) (StreamEvent, error) {
	ev, err := it.inner.Next(ctx)
	if err != nil {
		logLLMRound(ctx, roundLog{
			Provider: it.providerID,
			Model:    it.model,
			Attempts: it.attempts,
			Dur:      time.Since(it.started),
			Err:      err,
		})
		slog.ErrorContext(ctx, "llm stream error",
			"provider", it.providerID, "model", it.model, "err", redactError(err))
		return ev, err
	}
	switch ev.Type {
	case EventTextDelta:
		if it.logPrompts && it.preview.Len() < 500 {
			it.preview.WriteString(ev.Content)
		}
	case EventThinkingDelta:
		if it.logPrompts && it.preview.Len() < 500 {
			it.preview.WriteString(ev.Content)
		}
	case EventToolCallDelta:
		// Tool-call fragments are logged on EventDone via len(ev.ToolCalls).
	case EventDone:
		usage := Usage{}
		if ev.Usage != nil {
			usage = *ev.Usage
		}
		logLLMRound(ctx, roundLog{
			Provider:   it.providerID,
			Model:      it.model,
			StopReason: "stream_done",
			Usage:      usage,
			ToolCalls:  len(ev.ToolCalls),
			Attempts:   it.attempts,
			Dur:        time.Since(it.started),
		})
		logLLMResponse(ctx, roundLog{
			Provider:   it.providerID,
			Model:      it.model,
			StopReason: "stream_done",
			Usage:      usage,
			Content:    it.preview.String(),
			ToolCalls:  len(ev.ToolCalls),
			LogPrompts: it.logPrompts,
		})
	}
	return ev, nil
}

// Close implements StreamIterator.
func (it *loggingIterator) Close() error {
	return it.inner.Close()
}

// logLLMRequest logs the outgoing request at DEBUG. No-ops when DEBUG is disabled.
func logLLMRequest(ctx context.Context, providerID string, req *Request, logPrompts bool) {
	if !slog.Default().Enabled(ctx, slog.LevelDebug) {
		return
	}
	tools := make([]string, len(req.Tools))
	for i, t := range req.Tools {
		tools[i] = t.Name
	}
	var userTurns, assistantTurns, toolResults int
	for _, m := range req.Messages {
		switch m.Role {
		case RoleUser:
			userTurns++
		case RoleAssistant:
			assistantTurns++
		case RoleTool:
			toolResults++
		}
	}
	slog.DebugContext(ctx, "llm request",
		"provider", providerID,
		"model", req.Model,
		"messages", len(req.Messages),
		"user_turns", userTurns,
		"assistant_turns", assistantTurns,
		"tool_results", toolResults,
		"tools_available", tools,
		"max_tokens", req.MaxTokens,
		"context_window", req.ContextWindow,
		"thinking_budget", req.ThinkingBudget,
		"stream", req.Stream,
	)
	if logPrompts {
		logLastUserMessage(ctx, req.Messages)
	}
}

// logLastUserMessage logs the most recent user message content (≤500 chars) at DEBUG.
func logLastUserMessage(ctx context.Context, messages []Message) {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role != RoleUser {
			continue
		}
		content := messages[i].Content
		if len(content) > 500 {
			content = content[:500] + "…"
		}
		slog.DebugContext(ctx, "llm request last user message", "content", content)
		return
	}
}

type roundLog struct {
	Provider   string
	Model      string
	StopReason string
	Usage      Usage
	Content    string
	ToolCalls  int
	Attempts   int
	Dur        time.Duration
	Err        error
	LogPrompts bool
}

// logLLMResponse logs the response metadata at DEBUG. No-ops when DEBUG is disabled.
func logLLMResponse(ctx context.Context, rec roundLog) {
	if !slog.Default().Enabled(ctx, slog.LevelDebug) {
		return
	}
	args := []any{
		"provider", rec.Provider,
		"model", rec.Model,
		"stop_reason", rec.StopReason,
		"input_tokens", rec.Usage.InputTokens,
		"output_tokens", rec.Usage.OutputTokens,
		"cache_read", rec.Usage.CacheReadTokens,
		"cache_write", rec.Usage.CacheWriteTokens,
		"cache_hit_rate", rec.Usage.CacheHitRate(),
		"tool_calls", rec.ToolCalls,
	}
	if rec.LogPrompts {
		preview := rec.Content
		if len(preview) > 500 {
			preview = preview[:500] + "…"
		}
		args = append(args, "content_preview", preview)
	}
	slog.DebugContext(ctx, "llm response", args...)
}

func logLLMRound(ctx context.Context, rec roundLog) {
	if rec.Attempts < 1 {
		rec.Attempts = 1
	}
	args := []any{
		"provider", rec.Provider,
		"model", rec.Model,
		"duration_ms", rec.Dur.Milliseconds(),
		"attempts", rec.Attempts,
		"stop_reason", rec.StopReason,
		"input_tokens", rec.Usage.InputTokens,
		"output_tokens", rec.Usage.OutputTokens,
		"cache_read", rec.Usage.CacheReadTokens,
		"cache_write", rec.Usage.CacheWriteTokens,
		"tool_calls", rec.ToolCalls,
	}
	if rec.Err != nil {
		args = append(args, "err", redactError(rec.Err))
	}
	slog.InfoContext(ctx, eventLLMRound, args...)
}
