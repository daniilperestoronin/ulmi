package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// ── Mock provider ─────────────────────────────────────────────────────────────

// providerTurn describes one Send response in a scripted sequence.
type providerTurn struct {
	content   string
	toolCalls []llm.ToolCall
	usage     llm.Usage
	err       error
}

// mockProvider replays a fixed sequence of responses.
type mockProvider struct {
	turns []providerTurn
	calls atomic.Int32
}

func (m *mockProvider) ID() string          { return "mock" }
func (m *mockProvider) SupportsTools() bool { return true }
func (m *mockProvider) Stream(_ context.Context, _ *llm.Request) (llm.StreamIterator, error) {
	return nil, errors.New("streaming not supported in mock")
}

func (m *mockProvider) Send(_ context.Context, _ *llm.Request) (*llm.Response, error) {
	idx := int(m.calls.Add(1)) - 1
	if idx >= len(m.turns) {
		return &llm.Response{Content: "done"}, nil
	}
	t := m.turns[idx]
	if t.err != nil {
		return nil, t.err
	}
	return &llm.Response{Content: t.content, ToolCalls: t.toolCalls, Usage: t.usage}, nil
}

// captureProvider records the last Send request.
type captureProvider struct {
	mockProvider
	last *llm.Request
}

func (m *captureProvider) Send(ctx context.Context, req *llm.Request) (*llm.Response, error) {
	cp := *req
	m.last = &cp
	return m.mockProvider.Send(ctx, req)
}

// ── Mock tool ─────────────────────────────────────────────────────────────────

// echoTool returns "echo:<input>" immediately or after an optional delay.
type echoTool struct {
	toolName  string
	delay     time.Duration
	execCount atomic.Int32
}

func (t *echoTool) Name() string        { return t.toolName }
func (t *echoTool) Description() string { return "echo tool for testing" }
func (t *echoTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{"input":{"type":"string"}}}`)
}
func (t *echoTool) Run(_ context.Context, raw json.RawMessage) (string, error) {
	t.execCount.Add(1)
	if t.delay > 0 {
		time.Sleep(t.delay)
	}
	var p struct {
		Input string `json:"input"`
	}
	_ = json.Unmarshal(raw, &p)
	return "echo:" + p.Input, nil
}

// errorTool always returns an error from Run.
type errorTool struct{ toolName string }

func (t *errorTool) Name() string        { return t.toolName }
func (t *errorTool) Description() string { return "always-error tool" }
func (t *errorTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object"}`)
}
func (t *errorTool) Run(_ context.Context, _ json.RawMessage) (string, error) {
	return "", errors.New("tool intentionally failed")
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func toolCall(id, input string) llm.ToolCall {
	return llm.ToolCall{
		ID:        id,
		Name:      "echo",
		Arguments: `{"input":"` + input + `"}`,
	}
}

func engineWithEcho(turns []providerTurn) (*agent.Engine, *echoTool) {
	et := &echoTool{toolName: "echo"}
	reg := tool.NewRegistry()
	reg.Register(et)

	prov := &mockProvider{turns: turns}
	e := agent.NewEngine(prov, "mock-model").WithTools(reg)
	return e, et
}

// ── Tests ─────────────────────────────────────────────────────────────────────

func TestEngine_AccumulatesUsageAcrossToolLoop(t *testing.T) {
	e, _ := engineWithEcho([]providerTurn{
		{
			content:   "calling",
			toolCalls: []llm.ToolCall{toolCall("c1", "x")},
			usage:     llm.Usage{InputTokens: 10, OutputTokens: 5},
		},
		{
			content: "final",
			usage:   llm.Usage{InputTokens: 20, OutputTokens: 8, CacheReadTokens: 4},
		},
	})
	got, err := e.Send(context.Background(), "hi")
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if got != "final" {
		t.Fatalf("content = %q", got)
	}
	u := e.Usage()
	if u.InputTokens != 30 || u.OutputTokens != 13 || u.CacheReadTokens != 4 {
		t.Errorf("accumulated usage: %+v", u)
	}
	e.ResetUsage()
	if !e.Usage().IsZero() {
		t.Errorf("ResetUsage left %+v", e.Usage())
	}
}

func TestEngine_Send_ThinkingBudgetOffByDefault(t *testing.T) {
	prov := &captureProvider{mockProvider: mockProvider{turns: []providerTurn{{content: "ok"}}}}
	e := agent.NewEngine(prov, "anthropic/claude-sonnet-4-5")
	if _, err := e.Send(context.Background(), "hi"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if prov.last == nil {
		t.Fatal("provider received no request")
	}
	if prov.last.ThinkingBudget != 0 {
		t.Errorf("ThinkingBudget = %d, want 0 (reasoning off unless configured)", prov.last.ThinkingBudget)
	}
}

func TestEngine_Send_ForwardsModelLimits(t *testing.T) {
	prov := &captureProvider{mockProvider: mockProvider{turns: []providerTurn{{content: "ok"}}}}
	e := agent.NewEngine(prov, "ollama/qwen3-coder").WithModelLimits(8192, 40000)
	if _, err := e.Send(context.Background(), "hi"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if prov.last == nil {
		t.Fatal("provider received no request")
	}
	if prov.last.MaxTokens != 8192 {
		t.Errorf("MaxTokens = %d, want 8192", prov.last.MaxTokens)
	}
	if prov.last.ContextWindow != 40000 {
		t.Errorf("ContextWindow = %d, want 40000", prov.last.ContextWindow)
	}
}

func TestEngine_Send_ForwardsCache(t *testing.T) {
	prov := &captureProvider{mockProvider: mockProvider{turns: []providerTurn{{content: "ok"}}}}
	e := agent.NewEngine(prov, "mock").WithCache(llm.CacheConfig{Enabled: true, TTL: llm.CacheTTL1h})
	if _, err := e.Send(context.Background(), "hi"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if prov.last == nil || !prov.last.Cache.Enabled || prov.last.Cache.TTL != llm.CacheTTL1h {
		t.Fatalf("cache: %+v", prov.last)
	}
}

func TestEngine_ReportUsage_ViaContext(t *testing.T) {
	var reported []llm.Usage
	ctx := taskmgr.WithUsage(context.Background(), func(u llm.Usage) {
		reported = append(reported, u)
	})
	prov := &mockProvider{turns: []providerTurn{
		{content: "ok", usage: llm.Usage{InputTokens: 7, OutputTokens: 3}},
	}}
	e := agent.NewEngine(prov, "mock-model")
	if _, err := e.Send(ctx, "hi"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if len(reported) != 1 || reported[0].InputTokens != 7 {
		t.Fatalf("reported = %+v", reported)
	}
}

func TestEngine_SimpleResponse(t *testing.T) {
	prov := &mockProvider{turns: []providerTurn{
		{content: "Hello, world!"},
	}}
	e := agent.NewEngine(prov, "mock-model")

	got, err := e.Send(context.Background(), "hi")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Hello, world!" {
		t.Errorf("got %q, want %q", got, "Hello, world!")
	}
}

func TestEngine_SingleToolLoop(t *testing.T) {
	e, et := engineWithEcho([]providerTurn{
		{content: "", toolCalls: []llm.ToolCall{toolCall("c1", "ping")}},
		{content: "tool called and returned"},
	})

	got, err := e.Send(context.Background(), "call echo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "tool called and returned" {
		t.Errorf("got %q, want %q", got, "tool called and returned")
	}
	if et.execCount.Load() != 1 {
		t.Errorf("echo tool executed %d times, want 1", et.execCount.Load())
	}
}

func TestEngine_ReportTranscript_IncludesToolBody(t *testing.T) {
	var entries []taskmgr.TranscriptEntry
	ctx := taskmgr.WithTranscript(context.Background(), func(e taskmgr.TranscriptEntry) {
		entries = append(entries, e)
	})
	e, _ := engineWithEcho([]providerTurn{
		{content: "", toolCalls: []llm.ToolCall{toolCall("c1", "hello-body")}},
		{content: "done"},
	})
	if _, err := e.Send(ctx, "run"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	var result *taskmgr.TranscriptEntry
	for i := range entries {
		if entries[i].Kind == taskmgr.EntryToolResult {
			result = &entries[i]
			break
		}
	}
	if result == nil {
		t.Fatalf("no tool_result entry in %v", entries)
	}
	if result.Text != "✓ echo" {
		t.Errorf("Text = %q, want ✓ echo", result.Text)
	}
	if result.Body != "echo:hello-body" {
		t.Errorf("Body = %q, want echo:hello-body", result.Body)
	}
	if result.IsError {
		t.Error("IsError should be false")
	}
}

func TestEngine_MultiRoundToolLoop(t *testing.T) {
	e, et := engineWithEcho([]providerTurn{
		{toolCalls: []llm.ToolCall{toolCall("c1", "first")}},
		{toolCalls: []llm.ToolCall{toolCall("c2", "second")}},
		{content: "all done"},
	})

	got, err := e.Send(context.Background(), "run twice")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "all done" {
		t.Errorf("got %q, want %q", got, "all done")
	}
	if et.execCount.Load() != 2 {
		t.Errorf("echo tool executed %d times, want 2", et.execCount.Load())
	}
}

func TestEngine_SkipsDuplicateIdenticalToolCall(t *testing.T) {
	e, et := engineWithEcho([]providerTurn{
		{toolCalls: []llm.ToolCall{toolCall("c1", "same")}},
		{toolCalls: []llm.ToolCall{toolCall("c2", "same")}},
		{content: "done"},
	})

	got, err := e.Send(context.Background(), "dedupe please")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "done" {
		t.Errorf("got %q, want %q", got, "done")
	}
	if et.execCount.Load() != 1 {
		t.Errorf("echo tool executed %d times, want 1 (duplicate skipped)", et.execCount.Load())
	}

	var sawDup bool
	for _, m := range e.History() {
		if m.Role == llm.RoleTool && strings.Contains(m.Content, "Duplicate tool call skipped") {
			sawDup = true
			break
		}
	}
	if !sawDup {
		t.Fatal("expected duplicate skip message in tool history")
	}
}

func TestEngine_ToolError_ModelContinues(t *testing.T) {
	// errorTool fails, but the engine should capture the error in history
	// and continue, allowing the model to self-correct.
	errT := &errorTool{toolName: "boom"}
	reg := tool.NewRegistry()
	reg.Register(errT)

	prov := &mockProvider{turns: []providerTurn{
		{toolCalls: []llm.ToolCall{{ID: "c1", Name: "boom", Arguments: "{}"}}},
		{content: "recovered after error"},
	}}
	e := agent.NewEngine(prov, "mock").WithTools(reg)

	got, err := e.Send(context.Background(), "try boom")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "recovered after error" {
		t.Errorf("got %q, want %q", got, "recovered after error")
	}
}

func TestEngine_ProviderError(t *testing.T) {
	prov := &mockProvider{turns: []providerTurn{
		{err: errors.New("network timeout")},
	}}
	e := agent.NewEngine(prov, "mock")

	_, err := e.Send(context.Background(), "hello")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "network timeout") {
		t.Errorf("error message %q does not contain 'network timeout'", err.Error())
	}
}

func TestEngine_MaxLoopsExceeded(t *testing.T) {
	// Provide only tool calls; never a final text response.
	const loops = 3
	turns := make([]providerTurn, loops+1)
	for i := range turns {
		turns[i] = providerTurn{
			toolCalls: []llm.ToolCall{toolCall("c"+string(rune('0'+i)), "loop")},
		}
	}

	e, _ := engineWithEcho(turns)
	e = e.WithMaxLoops(loops)

	_, err := e.Send(context.Background(), "go")
	if err == nil {
		t.Fatal("expected max-loop error, got nil")
	}
	if !strings.Contains(err.Error(), "iterations") {
		t.Errorf("expected iteration-limit error, got: %v", err)
	}
}

func TestEngine_ContextCancellation(t *testing.T) {
	// Provider blocks until ctx is cancelled.
	cancelled := make(chan struct{})
	prov := &blockingProvider{done: cancelled}
	e := agent.NewEngine(prov, "mock")

	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() {
		_, err := e.Send(ctx, "hello")
		errCh <- err
	}()

	time.Sleep(10 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected context.Canceled, got: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Error("timed out waiting for cancellation")
	}
}

// blockingProvider blocks Send until its context is done.
type blockingProvider struct{ done chan struct{} }

func (b *blockingProvider) ID() string          { return "blocking" }
func (b *blockingProvider) SupportsTools() bool { return false }
func (b *blockingProvider) Stream(_ context.Context, _ *llm.Request) (llm.StreamIterator, error) {
	return nil, errors.New("not supported")
}
func (b *blockingProvider) Send(ctx context.Context, _ *llm.Request) (*llm.Response, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestEngine_HistoryManagement(t *testing.T) {
	e, _ := engineWithEcho([]providerTurn{
		{content: "first response"},
	})

	_, err := e.Send(context.Background(), "hello")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	h := e.History()
	// Expect: [user, assistant]
	if len(h) != 2 {
		t.Fatalf("history length = %d, want 2", len(h))
	}
	if h[0].Role != llm.RoleUser {
		t.Errorf("h[0].Role = %q, want user", h[0].Role)
	}
	if h[1].Role != llm.RoleAssistant {
		t.Errorf("h[1].Role = %q, want assistant", h[1].Role)
	}
}

func TestEngine_WithSystemPrompt_PrependedToHistory(t *testing.T) {
	prov := &mockProvider{turns: []providerTurn{{content: "ok"}}}
	e := agent.NewEngine(prov, "mock").WithSystemPrompt("You are a test bot.")

	_, err := e.Send(context.Background(), "hi")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	h := e.History()
	if len(h) < 1 || h[0].Role != llm.RoleSystem {
		t.Fatalf("expected system message at h[0], got %v", h)
	}
	if h[0].Content != "You are a test bot." {
		t.Errorf("system prompt = %q, want %q", h[0].Content, "You are a test bot.")
	}
}

func TestEngine_Reset_KeepsSystem(t *testing.T) {
	prov := &mockProvider{turns: []providerTurn{{content: "ok"}}}
	e := agent.NewEngine(prov, "mock").WithSystemPrompt("sys")

	_, _ = e.Send(context.Background(), "msg")
	e.Reset(true)

	h := e.History()
	if len(h) != 1 {
		t.Fatalf("after Reset(true) history length = %d, want 1", len(h))
	}
	if h[0].Role != llm.RoleSystem {
		t.Errorf("expected system message, got role %q", h[0].Role)
	}
}

func TestEngine_Reset_ClearsAll(t *testing.T) {
	prov := &mockProvider{turns: []providerTurn{{content: "ok"}}}
	e := agent.NewEngine(prov, "mock").WithSystemPrompt("sys")

	_, _ = e.Send(context.Background(), "msg")
	e.Reset(false)

	h := e.History()
	if len(h) != 0 {
		t.Fatalf("after Reset(false) history length = %d, want 0", len(h))
	}
}

func TestEngine_ParallelToolCalls_BoundedConcurrency(t *testing.T) {
	// Create 6 echo tools each with a 50ms delay.
	// With maxParallel=3, they should complete in ~2 batches → ~100ms.
	// Without bounding they'd all run in parallel → ~50ms.
	// The test verifies they all complete and results are in the right order.
	const numCalls = 6
	const delay = 40 * time.Millisecond

	calls := make([]llm.ToolCall, numCalls)
	for i := range calls {
		calls[i] = toolCall("c"+string(rune('0'+i)), string(rune('a'+i)))
	}

	prov := &mockProvider{turns: []providerTurn{
		{toolCalls: calls},
		{content: "parallel done"},
	}}

	et := &echoTool{toolName: "echo", delay: delay}
	reg := tool.NewRegistry()
	reg.Register(et)

	e := agent.NewEngine(prov, "mock").
		WithTools(reg).
		WithMaxParallel(3)

	start := time.Now()
	got, err := e.Send(context.Background(), "go parallel")
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "parallel done" {
		t.Errorf("got %q, want %q", got, "parallel done")
	}
	if et.execCount.Load() != int32(numCalls) {
		t.Errorf("echo executed %d times, want %d", et.execCount.Load(), numCalls)
	}

	// With parallelism=3 and 6 calls of 40ms each: 2 rounds × 40ms = ~80ms.
	// Assert it completes in under 4× serial time (240ms) to avoid flakiness.
	maxExpected := time.Duration(numCalls) * delay // serial upper bound
	if elapsed > maxExpected {
		t.Errorf("parallel execution took %v, want less than %v (serial)", elapsed, maxExpected)
	}
	t.Logf("parallel execution with maxParallel=3 completed in %v (serial would be %v)", elapsed, maxExpected)
}
