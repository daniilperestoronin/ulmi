package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	tueturn "github.com/daniilperestoronin/ulmi/internal/tui/turn"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// Turn tests sit next to the type. Constructors are unexported, so these stay
// package tui rather than tui_test. Busy / Cancel / Start do not construct
// App; loop-adapter tests that refresh chat still go through New.

func TestTurn_ToolExecEvents_PerTurn(t *testing.T) {
	t.Parallel()
	tr := newTurn()
	if tr.ToolExecEvents != nil {
		t.Fatal("new turn must not hold a tool-exec channel")
	}
	ch := make(chan tea.Msg)
	tr.ToolExecEvents = ch
	other := newTurn()
	if other.ToolExecEvents != nil {
		t.Fatal("turns must not share toolExecEvents")
	}
	if tr.ToolExecEvents != ch {
		t.Fatal("toolExecEvents must live on Turn")
	}
}

func TestTurn_BusyAndCancel(t *testing.T) {
	t.Parallel()

	tr := newTurn()
	if tr.Busy() {
		t.Fatal("new turn must be idle")
	}
	tr.Stream.Streaming = true
	if !tr.Busy() {
		t.Fatal("streaming turn is busy")
	}
	tr.Stream.Streaming = false
	tr.Stream.ToolRunning = true
	if !tr.Busy() {
		t.Fatal("tool-running turn is busy")
	}

	cancelled := false
	tr.Stream.Stop = func() { cancelled = true }
	tr.Cancel()
	if !cancelled {
		t.Fatal("Cancel must invoke stopStream")
	}
}

func TestTurn_Start_OpensStreamAndResetsTrackers(t *testing.T) {
	t.Parallel()

	p := &startProvider{}
	tr := newTurn()
	tr.Stream.AgentLoop = agent.LoopState{Round: 3, MaxLoops: 5}
	cmd := tr.Start(t.Context(), p, &llm.Request{Model: "m"})
	if cmd == nil {
		t.Fatal("Start must return an open-stream cmd")
	}
	if tr.ReadTracker == nil || tr.CallCache == nil {
		t.Fatal("Start must allocate per-turn trackers")
	}
	if tr.Stream.AgentLoop.Round != 0 {
		t.Fatalf("agentLoop.Round = %d, want 0 after reset", tr.Stream.AgentLoop.Round)
	}
	if !tr.Stream.Streaming {
		t.Fatal("Start must mark the stream as in flight")
	}
	if tr.ID == "" || len(tr.ID) != 16 {
		t.Fatalf("turn id = %q, want 16 hex chars", tr.ID)
	}
	if got := logAttr(tr.Stream.Ctx, logger.AttrTurnID); got != tr.ID {
		t.Fatalf("streamCtx turn_id = %q, want %q", got, tr.ID)
	}
	msg := cmd()
	opened, ok := msg.(tueturn.StreamOpenedMsg)
	if !ok || opened.Iter == nil {
		t.Fatalf("open cmd returned %#v", msg)
	}
}

func TestTurn_OnStreamDone_Stop(t *testing.T) {
	t.Parallel()
	tr := newTurn()
	out, cmd := tr.OnStreamDone(StreamDoneInput{AssistantText: "hello"})
	if cmd != nil {
		t.Fatal("stop must not return a cmd")
	}
	if out.Kind != tueturn.OutcomeTurnStop {
		t.Fatalf("Kind = %d, want TurnStop", out.Kind)
	}
	if out.Assistant.Role != llm.RoleAssistant || out.Assistant.Content != "hello" {
		t.Fatalf("Assistant = %+v", out.Assistant)
	}
}

func TestTurn_OnStreamDone_NeedTools(t *testing.T) {
	t.Parallel()
	tr := newTurn()
	calls := []llm.ToolCall{{ID: "1", Name: "bash"}}
	out, cmd := tr.OnStreamDone(StreamDoneInput{
		ToolCalls:     calls,
		AssistantText: "calling",
		ToolsAttached: true,
	})
	if cmd != nil {
		t.Fatal("need-tools must not open a stream itself")
	}
	if out.Kind != tueturn.OutcomeNeedTools {
		t.Fatalf("Kind = %d, want NeedTools", out.Kind)
	}
	if len(out.Calls) != 1 || out.Calls[0].Name != "bash" {
		t.Fatalf("Calls = %+v", out.Calls)
	}
	if tr.Stream.PendingAssistantText != "calling" {
		t.Fatalf("pendingAssistantText = %q, want calling", tr.Stream.PendingAssistantText)
	}
}

func TestTurn_OnStreamDone_NeedConfirm(t *testing.T) {
	t.Parallel()
	tr := newTurn()
	eval := func(llm.ToolCall) (permission.Level, string) {
		return permission.Ask, "ls"
	}
	out, _ := tr.OnStreamDone(StreamDoneInput{
		ToolCalls:     []llm.ToolCall{{ID: "1", Name: "bash"}},
		AssistantText: "calling",
		ToolsAttached: true,
		Eval:          eval,
	})
	if out.Kind != tueturn.OutcomeNeedConfirm {
		t.Fatalf("Kind = %d, want NeedConfirm", out.Kind)
	}
	if len(out.Ask) != 1 || out.Ask[0].Subject != "ls" {
		t.Fatalf("Ask = %+v", out.Ask)
	}
}

func TestTurn_OnStreamDone_ErrorNoRegistry(t *testing.T) {
	t.Parallel()
	tr := newTurn()
	tr.StartedAt = time.Now()
	out, cmd := tr.OnStreamDone(StreamDoneInput{
		ToolCalls:     []llm.ToolCall{{ID: "1", Name: "bash"}},
		ToolsAttached: false,
	})
	if cmd != nil {
		t.Fatal("error must not return a cmd")
	}
	if out.Kind != tueturn.OutcomeError || out.Err == nil {
		t.Fatalf("Kind/Err = %d %v, want Error", out.Kind, out.Err)
	}
	if tr.EndErr == nil {
		t.Fatal("noteEndErr must record the DecideNext error")
	}
}

func TestTurn_OnStreamDone_WrapUpStops(t *testing.T) {
	t.Parallel()
	tr := newTurn()
	out, _ := tr.OnStreamDone(StreamDoneInput{
		ToolCalls:     []llm.ToolCall{{ID: "1", Name: "bash"}},
		ToolsAttached: true,
		WrapUp:        true,
		AssistantText: "bye",
	})
	if out.Kind != tueturn.OutcomeTurnStop {
		t.Fatalf("Kind = %d, want TurnStop on wrap-up", out.Kind)
	}
	if out.Assistant.Content != "bye" {
		t.Fatalf("Assistant.Content = %q", out.Assistant.Content)
	}
}

func TestTurn_OnToolsDone_ContinuesStream(t *testing.T) {
	t.Parallel()
	tr := newTurn()
	tr.Stream.AgentLoop = agent.LoopState{Round: 0, MaxLoops: 5}
	hist := []llm.Message{{Role: llm.RoleUser, Content: "q"}}
	out, cmd := tr.OnToolsDone(ToolsDoneInput{History: hist})
	if cmd != nil {
		t.Fatal("OnToolsDone must not return a cmd")
	}
	if out.Kind != tueturn.OutcomeContinueStream || !out.Reopen {
		t.Fatalf("Kind/Reopen = %d %v, want ContinueStream", out.Kind, out.Reopen)
	}
	if len(out.History) != 1 {
		t.Fatalf("History = %+v", out.History)
	}
}

func TestTurn_OnToolsDone_MaxLoopsIsError(t *testing.T) {
	t.Parallel()
	tr := newTurn()
	tr.StartedAt = time.Now()
	tr.Stream.AgentLoop = agent.LoopState{Round: 2, MaxLoops: 3}
	out, _ := tr.OnToolsDone(ToolsDoneInput{
		History: []llm.Message{{Role: llm.RoleUser, Content: "q"}},
	})
	if out.Kind != tueturn.OutcomeError || out.Err == nil {
		t.Fatalf("Kind/Err = %d %v, want Error", out.Kind, out.Err)
	}
	if tr.Stream.AgentLoop.Round != 3 {
		t.Fatalf("Round = %d, want 3", tr.Stream.AgentLoop.Round)
	}
}

func TestTurn_HandleStreamDone_UsesDecideNext(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	app.chat.AddMessage("assistant", "calling tools")
	app.deps.tools = nil

	m, _, ok := handleStreamDone(app, streamDoneMsg{
		ToolCalls: []llm.ToolCall{{ID: "1", Name: "bash"}},
	})
	if !ok {
		t.Fatal("handleStreamDone must claim the message")
	}
	got, ok := m.(App)
	if !ok {
		t.Fatalf("model type %T", m)
	}
	if got.turn.Stream.Streaming {
		t.Fatal("DecideNext must stop when tools are requested without a registry")
	}
	if !strings.Contains(got.chat.View(got.Theme()), "no tool registry") {
		t.Fatalf("chat should mention the missing registry, got:\n%s", got.chat.View(got.Theme()))
	}
}

func TestTurn_HandleToolResults_CallsAfterToolRound(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	app.turn.Stream.AgentLoop = agent.LoopState{Round: 2, MaxLoops: 3}

	m, _ := handleToolResults(app, tueturn.ToolsExecutedMsg{})
	got, ok := m.(App)
	if !ok {
		t.Fatalf("model type %T", m)
	}
	if got.turn.Stream.Streaming {
		t.Fatal("must not open another stream after maxLoops")
	}
	if got.turn.Stream.AgentLoop.Round != 3 {
		t.Fatalf("Round = %d, want 3 (AfterToolRound)", got.turn.Stream.AgentLoop.Round)
	}
}

type startProvider struct{}

func (startProvider) ID() string          { return "mock" }
func (startProvider) SupportsTools() bool { return false }
func (startProvider) Send(context.Context, *llm.Request) (*llm.Response, error) {
	return &llm.Response{}, nil
}
func (startProvider) Stream(context.Context, *llm.Request) (llm.StreamIterator, error) {
	return emptyIter{}, nil
}

type emptyIter struct{}

func (emptyIter) Next(context.Context) (llm.StreamEvent, error) {
	return llm.StreamEvent{Type: llm.EventDone}, nil
}
func (emptyIter) Close() error { return nil }

func TestTurn_OpenStream_KeepsTurnIDAcrossRounds(t *testing.T) {
	t.Parallel()

	p := &startProvider{}
	tr := newTurn()
	_ = tr.Start(t.Context(), p, &llm.Request{Model: "m"})
	id := tr.ID
	_ = tr.OpenStream(t.Context(), p, &llm.Request{Model: "m"})
	if tr.ID != id {
		t.Fatalf("turn id changed across openStream: %q -> %q", id, tr.ID)
	}
	if got := logAttr(tr.Stream.Ctx, logger.AttrTurnID); got != id {
		t.Fatalf("reopened stream turn_id = %q, want %q", got, id)
	}
}

func TestApp_StartTurn_AttachesSessionIdentity(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.sess.ID = "sess-9"
	app, cmd := startTurn(app)
	if cmd == nil {
		t.Fatal("startTurn must open a stream")
	}
	ctx := app.turn.Stream.Ctx
	if got := logAttr(ctx, logger.AttrSessionID); got != "sess-9" {
		t.Errorf("session_id = %q, want sess-9", got)
	}
	if got := logAttr(ctx, logger.AttrModel); got != "ollama/qwen3" {
		t.Errorf("model = %q, want ollama/qwen3", got)
	}
	if got := logAttr(ctx, logger.AttrTurnID); got == "" {
		t.Fatal("missing turn_id on stream ctx")
	}
}

func TestApp_LoadSession_IdentityOnNextTurn(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	m, _ := loadSession(app, &session.Session{
		ID:       "loaded-1",
		Title:    "t",
		Model:    "ollama/qwen3",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
	})
	got, ok := m.(App)
	if !ok {
		t.Fatalf("model type %T", m)
	}
	got, _ = startTurn(got)
	if id := logAttr(got.turn.Stream.Ctx, logger.AttrSessionID); id != "loaded-1" {
		t.Errorf("session_id after load = %q, want loaded-1", id)
	}
}

func logAttr(ctx context.Context, key string) string {
	for _, a := range logger.Attrs(ctx) {
		if a.Key == key {
			return a.Value.String()
		}
	}
	return ""
}

func TestTurn_ResetTrackers_ReplacesCache(t *testing.T) {
	t.Parallel()

	tr := newTurn()
	old := tool.NewCallCache()
	tr.CallCache = old
	tr.ResetTrackers()
	if tr.CallCache == nil || tr.CallCache == old {
		t.Fatal("resetTrackers must allocate a new call cache")
	}
}
