package agent

import (
	"context"
	"log/slog"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tokencounter"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

const (
	defaultMaxParallel = 10
)

// Engine orchestrates the LLM conversation loop with tool use.
//
// It is designed for non-interactive (headless) use: it calls Completer
// (SendCompleter wraps Provider.Send), processes tool calls synchronously
// in bounded parallel goroutines, and loops until the model produces a
// final response or the context is cancelled.
//
// Loop cap and compact circuit-breaker policy live in LoopState and
// CompactBreaker. Orchestration (complete → tools → compact → AfterTools)
// lives in RunLoop; the TUI tea.Cmd adapter calls DecideNext / AfterToolRound
// for the same steps instead of Engine.Send.
type Engine struct {
	provider      llm.Provider
	model         string
	tools         *tool.Registry
	history       []llm.Message
	maxParallel   int
	maxLoops      int
	maxTokens     int
	contextWindow int
	usage         llm.Usage // accumulated across Send loops
	cache         llm.CacheConfig
	// compactFailures counts consecutive auto-compaction attempts that removed
	// nothing; once it reaches MaxCompactFailures the engine stops retrying so
	// an over-full, incompressible history does not compact every loop.
	compactFailures int
}

// NewEngine constructs an Engine for the given provider and model.
func NewEngine(provider llm.Provider, model string) *Engine {
	return &Engine{
		provider:    provider,
		model:       model,
		maxParallel: defaultMaxParallel,
		maxLoops:    DefaultMaxLoops,
	}
}

// WithTools attaches a tool registry, enabling tool use during the loop.
func (e *Engine) WithTools(reg *tool.Registry) *Engine {
	e.tools = reg
	return e
}

// WithSystemPrompt prepends a system message to the conversation history.
// Calling this multiple times replaces the previous system prompt.
func (e *Engine) WithSystemPrompt(prompt string) *Engine {
	if prompt == "" {
		return e
	}
	sys := llm.Message{Role: llm.RoleSystem, Content: prompt}
	if len(e.history) > 0 && e.history[0].Role == llm.RoleSystem {
		e.history[0] = sys
		return e
	}
	e.history = append([]llm.Message{sys}, e.history...)
	return e
}

// WithMaxParallel sets the maximum number of concurrently-executing tool calls.
// Values ≤ 0 are ignored. Default is 10.
func (e *Engine) WithMaxParallel(n int) *Engine {
	if n > 0 {
		e.maxParallel = n
	}
	return e
}

// WithMaxLoops sets the upper bound on tool-loop iterations to prevent infinite
// cycles. Values ≤ 0 are ignored. Default is 20.
func (e *Engine) WithMaxLoops(n int) *Engine {
	if n > 0 {
		e.maxLoops = n
	}
	return e
}

// WithModelLimits sets max output tokens and context window forwarded to the
// provider (Ollama uses context window as num_ctx). Values ≤ 0 are ignored.
func (e *Engine) WithModelLimits(maxTokens, contextWindow int) *Engine {
	if maxTokens > 0 {
		e.maxTokens = maxTokens
	}
	if contextWindow > 0 {
		e.contextWindow = contextWindow
	}
	return e
}

// WithCache sets prompt-caching options forwarded on every LLM request.
func (e *Engine) WithCache(cache llm.CacheConfig) *Engine {
	e.cache = cache
	return e
}

// History returns a snapshot of the current conversation history.
func (e *Engine) History() []llm.Message {
	out := make([]llm.Message, len(e.history))
	copy(out, e.history)
	return out
}

// WithHistory replaces the conversation history (used to resume a sub-agent).
// A leading system prompt already on the engine is preserved when hist has none.
func (e *Engine) WithHistory(hist []llm.Message) *Engine {
	if len(hist) == 0 {
		return e
	}
	var sys llm.Message
	hasSys := len(e.history) > 0 && e.history[0].Role == llm.RoleSystem
	if hasSys {
		sys = e.history[0]
	}
	e.history = append([]llm.Message(nil), hist...)
	if hasSys && (len(e.history) == 0 || e.history[0].Role != llm.RoleSystem) {
		e.history = append([]llm.Message{sys}, e.history...)
	}
	return e
}

// Usage returns accumulated token usage across all Send loops since creation
// or the last ResetUsage call.
func (e *Engine) Usage() llm.Usage {
	return e.usage
}

// ResetUsage clears accumulated token counters without touching history.
func (e *Engine) ResetUsage() {
	e.usage = llm.Usage{}
}

// Reset clears conversation history.
// When keepSystem is true the first system message (if any) is preserved.
func (e *Engine) Reset(keepSystem bool) {
	if keepSystem && len(e.history) > 0 && e.history[0].Role == llm.RoleSystem {
		e.history = e.history[:1]
		return
	}
	e.history = e.history[:0]
}

// Send appends userMsg to the conversation and runs the tool loop until the
// model produces a final (non-tool-calling) response or ctx is cancelled.
//
// Tool errors (Result.IsError == true) are surfaced in history so the model
// can self-correct; they do not abort the loop.
//
// Returns the model's final text content and any terminal error.
func (e *Engine) Send(ctx context.Context, userMsg string) (string, error) {
	return e.runLoop(ctx, userMsg, SendCompleter{Provider: e.provider})
}

// Stream runs the same tool loop as Send and forwards visible text as it arrives.
// Returning an error from onText stops the turn before further tools execute.
func (e *Engine) Stream(ctx context.Context, userMsg string, onText func(string) error) (string, error) {
	return e.runLoop(ctx, userMsg, StreamCompleter{Provider: e.provider, OnText: onText})
}

func (e *Engine) runLoop(ctx context.Context, userMsg string, completer Completer) (string, error) {
	started := time.Now()
	ctx = logger.WithAttrs(ctx,
		slog.String(logger.AttrTurnID, logger.NewTurnID()),
		slog.String(logger.AttrModel, e.model),
	)
	logger.LogTurnStart(ctx, "")

	ctx = tool.EnsureReadTracker(ctx)
	ctx = tool.EnsureCallCache(ctx)

	nTools := 0
	content, hist, usage, err := RunLoop(ctx, LoopInput{
		History:       e.history,
		UserMsg:       userMsg,
		Completer:     completer,
		MaxLoops:      e.maxLoops,
		ToolsAttached: e.tools != nil,
		WrapUp:        taskmgr.IsCancelFrame(userMsg),
		BuildRequest:  e.buildLoopRequest,
		ExecuteTools: func(ctx context.Context, calls []llm.ToolCall) []tool.Result {
			results := e.executeLoopTools(ctx, calls)
			nTools += len(results)
			return results
		},
		Compact: func(h []llm.Message) []llm.Message {
			out := e.compactLoopHistory(ctx, h)
			taskmgr.ReportHistory(ctx, out)
			return out
		},
		BetweenRounds: e.injectSteerCancel,
		Observer:      engineObserver{e: e},
	})
	e.history = hist
	e.usage = e.usage.Add(usage)
	if err == nil {
		taskmgr.ReportHistory(ctx, e.history)
	}
	logger.LogTurnEnd(ctx, logger.TurnEnd{
		DurationMS:   time.Since(started).Milliseconds(),
		InputTokens:  usage.InputTokens,
		OutputTokens: usage.OutputTokens,
		CacheRead:    usage.CacheReadTokens,
		CacheWrite:   usage.CacheWriteTokens,
		NTools:       nTools,
		Stop:         TurnStop(err),
		Err:          err,
	})
	return content, err
}

func (e *Engine) buildLoopRequest(history []llm.Message, wrapUp bool) *llm.Request {
	req := &llm.Request{
		Model:         e.model,
		Messages:      history,
		MaxTokens:     e.maxTokens,
		ContextWindow: e.contextWindow,
		Cache:         e.cache,
	}
	if e.tools != nil && !wrapUp {
		req.Tools = e.tools.Definitions()
	}
	return req
}

func (e *Engine) executeLoopTools(ctx context.Context, calls []llm.ToolCall) []tool.Result {
	if e.tools == nil {
		return nil
	}
	return e.tools.ExecuteAll(ctx, calls,
		tool.WithParallelism(e.maxParallel),
		tool.WithInvokeHook(e.reportToolInvoke),
	)
}

func (e *Engine) compactLoopHistory(ctx context.Context, history []llm.Message) []llm.Message {
	e.history = history
	e.maybeCompactHistory(ctx)
	return e.history
}

func (e *Engine) injectSteerCancel(ctx context.Context, history []llm.Message, round int) ([]llm.Message, bool) {
	if round == 0 {
		return history, false
	}
	for {
		msg, ok := taskmgr.TrySteer(ctx)
		if !ok {
			break
		}
		history = append(history, llm.Message{Role: llm.RoleUser, Content: msg})
	}
	if reason, ok := taskmgr.TryGraceCancel(ctx); ok {
		history = append(history, llm.Message{
			Role:    llm.RoleUser,
			Content: taskmgr.FormatCancelFrame(reason),
		})
		return history, true
	}
	return history, false
}

type engineObserver struct{ e *Engine }

// OnUsage implements Observer.
func (engineObserver) OnUsage(ctx context.Context, u llm.Usage) {
	taskmgr.ReportUsage(ctx, u)
}

// OnAssistant implements Observer.
func (engineObserver) OnAssistant(ctx context.Context, content string) {
	taskmgr.ReportTranscript(ctx, taskmgr.EntryAssistant, content)
}

// OnToolResult implements Observer.
func (o engineObserver) OnToolResult(ctx context.Context, r tool.Result) {
	o.e.reportToolResult(ctx, r)
}

// CompactHistory trims the conversation history to stay within the context
// window, preserving the system prompt and the last keepLast messages.
//
// It delegates to tokencounter.CompactHistory so the engine can be kept
// context-aware without holding a copy of the token counter.
// Returns the number of messages removed (0 if no compaction was necessary).
func (e *Engine) CompactHistory(keepLast int) int {
	counter := tokencounter.New(e.model)
	result := counter.CompactHistory(e.history, keepLast)
	e.history = result.History
	return result.RemovedCount
}

func (e *Engine) maybeCompactHistory(ctx context.Context) {
	if e.contextWindow <= 0 {
		return
	}
	breaker := CompactBreaker{Failures: e.compactFailures}
	counter := tokencounter.New(e.model)
	before := counter.EstimateMessages(e.history)
	if breaker.Tripped() {
		logger.LogCompact(ctx, logger.CompactInfo{
			TokensBefore:   before,
			TokensAfter:    before,
			BreakerTripped: true,
		})
		return
	}
	if before < tokencounter.AutoCompactThreshold(e.contextWindow, 0) {
		return
	}
	removed := e.CompactHistory(6)
	after := counter.EstimateMessages(e.history)
	breaker.Record(removed)
	e.compactFailures = breaker.Failures
	logger.LogCompact(ctx, logger.CompactInfo{
		Removed:        removed,
		TokensBefore:   before,
		TokensAfter:    after,
		BreakerTripped: breaker.Tripped(),
	})
}

func (e *Engine) reportToolInvoke(ctx context.Context, call llm.ToolCall) {
	taskmgr.ReportTranscript(ctx, taskmgr.EntryToolInvoke, call.Name)
}

func (e *Engine) reportToolResult(ctx context.Context, r tool.Result) {
	prefix := "✓"
	if r.IsError {
		prefix = "⚠"
	}
	// Persist head/tail-limited body for the human Session view only.
	// Parent job.Result / LimitResultForModel paths are unchanged.
	taskmgr.ReportTranscriptEntry(ctx, taskmgr.TranscriptEntry{
		Kind:    taskmgr.EntryToolResult,
		Text:    prefix + " " + r.ToolName,
		Body:    taskmgr.LimitTranscriptBody(r.Output),
		IsError: r.IsError,
	})
}
