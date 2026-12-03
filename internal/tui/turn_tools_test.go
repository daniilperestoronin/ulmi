package tui

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tueturn "github.com/daniilperestoronin/ulmi/internal/tui/turn"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

type turnStubTool struct {
	name string
	out  string
}

func (s *turnStubTool) Name() string { return s.name }
func (s *turnStubTool) Description() string {
	return s.name
}
func (s *turnStubTool) Schema() json.RawMessage {
	return json.RawMessage(`{"type":"object"}`)
}
func (s *turnStubTool) Run(context.Context, json.RawMessage) (string, error) {
	return s.out, nil
}

func TestScreenToolCalls_SplitsAllowAskDeny(t *testing.T) {
	t.Parallel()

	eval := func(call llm.ToolCall) (permission.Level, string) {
		switch call.Name {
		case "read":
			return permission.Allow, ""
		case "bash":
			return permission.Ask, "ls"
		case "write":
			return permission.Deny, "x"
		default:
			return permission.Allow, ""
		}
	}
	allow, ask, denied := tueturn.ScreenToolCalls([]llm.ToolCall{
		{ID: "1", Name: "read"},
		{ID: "2", Name: "bash"},
		{ID: "3", Name: "write"},
	}, eval)
	if len(allow) != 1 || allow[0].Name != "read" {
		t.Fatalf("allow = %+v, want [read]", allow)
	}
	if len(ask) != 1 || ask[0].Call.Name != "bash" || ask[0].Subject != "ls" {
		t.Fatalf("ask = %+v, want bash/ls", ask)
	}
	if len(denied) != 1 || denied[0].ToolName != "write" || !denied[0].IsError {
		t.Fatalf("denied = %+v, want write error", denied)
	}
}

func TestTurn_HandleToolCalls_ReturnsKindsWithoutApp(t *testing.T) {
	t.Parallel()
	tr := newTurn()
	eval := PermEval(func(call llm.ToolCall) (permission.Level, string) {
		switch call.Name {
		case "bash":
			return permission.Ask, "ls"
		case "write":
			return permission.Deny, "x"
		default:
			return permission.Allow, ""
		}
	})
	ask := tr.HandleToolCalls([]llm.ToolCall{{ID: "1", Name: "bash"}}, eval)
	if ask.Kind != tueturn.OutcomeNeedConfirm || len(ask.Ask) != 1 {
		t.Fatalf("ask = %+v", ask)
	}
	deny := tr.HandleToolCalls([]llm.ToolCall{{ID: "1", Name: "write"}}, eval)
	if deny.Kind != tueturn.OutcomeNeedTools || len(deny.Denied) != 1 || len(deny.Allow) != 0 {
		t.Fatalf("deny = %+v", deny)
	}
	allow := tr.HandleToolCalls([]llm.ToolCall{{ID: "1", Name: "read"}}, eval)
	if allow.Kind != tueturn.OutcomeNeedTools || len(allow.Allow) != 1 {
		t.Fatalf("allow = %+v", allow)
	}
}

func TestTurn_HandleToolCalls_AskShowsConfirm(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	app.perm.Eval = permission.New(config.PermissionsConfig{
		Tools: map[string]string{"bash": "ask"},
	}, nil)

	calls := []llm.ToolCall{
		{ID: "1", Name: "bash", Arguments: `{"command":"ls"}`},
	}
	out := app.turn.HandleToolCalls(calls, permEval(app))
	if out.Kind != tueturn.OutcomeNeedConfirm {
		t.Fatalf("Kind = %d, want NeedConfirm", out.Kind)
	}
	got, cmd := app.applyTurnOutcome(out)
	if cmd != nil {
		t.Fatal("ask must wait for confirm, not start a batch")
	}
	if !got.overlay.ShowConfirm {
		t.Fatal("confirm overlay must open")
	}
	if got.perm.Pending == nil || len(got.perm.Pending.ToAsk) != 1 {
		t.Fatal("pendingState must hold the ask queue")
	}
	if got.turn.ToolExecEvents != nil {
		t.Fatal("must not start ExecuteAll while confirming")
	}
}

func TestTurn_HandleToolCalls_DenySkipsExecute(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	app.perm.Eval = permission.New(config.PermissionsConfig{
		Tools: map[string]string{"write": "deny"},
	}, nil)

	calls := []llm.ToolCall{
		{ID: "1", Name: "write", Arguments: `{"path":"a"}`},
	}
	out := app.turn.HandleToolCalls(calls, permEval(app))
	if out.Kind != tueturn.OutcomeNeedTools || len(out.Allow) != 0 || len(out.Denied) != 1 {
		t.Fatalf("out = %+v, want NeedTools with one deny", out)
	}
	got, cmd := app.applyTurnOutcome(out)
	if !strings.Contains(got.chat.View(got.Theme()), "permission denied") {
		t.Fatalf("chat should mention deny, got:\n%s", got.chat.View(got.Theme()))
	}
	if got.turn.ToolExecEvents != nil {
		t.Fatal("deny-only batch must not open a listen channel")
	}
	if cmd == nil {
		t.Fatal("deny-only must still return a tueturn.ToolsExecutedMsg cmd")
	}
	msg := cmd()
	tm, ok := msg.(tueturn.ToolsExecutedMsg)
	if !ok || len(tm.Results) != 1 || !tm.Results[0].IsError {
		t.Fatalf("cmd = %#v, want one error result", msg)
	}
}

func TestTurn_ExecuteToolsCmd_SetsListenChannel(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&turnStubTool{name: "echo", out: "hi"})
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	app.deps.tools = reg
	app.turn.ResetTrackers()

	m, cmd := app.turn.ExecuteToolsCmd(toolEnv(app), []llm.ToolCall{
		{ID: "1", Name: "echo", Arguments: "{}"},
	}, nil)
	if m.Kind != tueturn.OutcomeNone {
		t.Fatalf("Kind = %d, want batch cmd not StreamBash", m.Kind)
	}
	got := app
	got = beginToolRun(got)
	if cmd == nil {
		t.Fatal("executeToolsCmd must return listen + timeout + spinner")
	}
	if got.turn.ToolExecEvents == nil {
		t.Fatal("toolExecEvents must live on Turn")
	}
	if !got.turn.Stream.ToolRunning {
		t.Fatal("beginToolRun must mark the turn as running tools")
	}
	select {
	case msg := <-got.turn.ToolExecEvents:
		tm, ok := msg.(tueturn.ToolsExecutedMsg)
		if !ok {
			t.Fatalf("event type %T", msg)
		}
		if len(tm.Results) != 1 || tm.Results[0].Output != "hi" {
			t.Fatalf("results = %+v, want echo hi", tm.Results)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for tueturn.ToolsExecutedMsg")
	}
}

func TestTurn_HandleStreamDone_DispatchesTools(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(&turnStubTool{name: "echo", out: "ok"})
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	app.chat.AddMessage("assistant", "calling tools")
	app.deps.tools = reg
	app.turn.ResetTrackers()

	m, cmd, ok := handleStreamDone(app, streamDoneMsg{
		ToolCalls: []llm.ToolCall{{ID: "1", Name: "echo", Arguments: "{}"}},
	})
	if !ok {
		t.Fatal("handleStreamDone must claim the message")
	}
	got, ok := m.(App)
	if !ok {
		t.Fatalf("model type %T", m)
	}
	if cmd == nil {
		t.Fatal("DecideNext → tools must start a batch")
	}
	if got.turn.ToolExecEvents == nil {
		t.Fatal("tool batch must set toolExecEvents on Turn")
	}
}

func TestTurn_ToolListenCmd_NilEvents(t *testing.T) {
	t.Parallel()
	if newTurn().ToolListenCmd() != nil {
		t.Fatal("nil toolExecEvents must yield a nil listen cmd")
	}
}

func TestTurn_ToolExecContext_AttachesWorkspace(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	dir := t.TempDir()
	app.status.Dir = dir
	app.turn.ResetTrackers()
	tracker := app.turn.ReadTracker

	ctx := app.turn.ToolExecContext(toolEnv(app), nil)
	want, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := tool.WorkspaceFromContext(ctx); got != want {
		t.Fatalf("workspace = %q, want %q", got, want)
	}
	if tool.ReadTrackerFromContext(ctx) != tracker {
		t.Fatal("must reuse Turn.ReadTracker")
	}
}

func TestTurn_ToolExecContext_NoApp(t *testing.T) {
	t.Parallel()
	tr := newTurn()
	tr.ResetTrackers()
	dir := t.TempDir()
	ctx := tr.ToolExecContext(ToolEnv{Ctx: t.Context(), Workspace: dir}, nil)
	want, err := filepath.Abs(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := tool.WorkspaceFromContext(ctx); got != want {
		t.Fatalf("workspace = %q, want %q", got, want)
	}
	if tool.ReadTrackerFromContext(ctx) != tr.ReadTracker {
		t.Fatal("must attach Turn.ReadTracker from ToolEnv path")
	}
}

func TestTurn_ToolExecContext_NilIsCanceled(t *testing.T) {
	t.Parallel()
	ctx := newTurn().ToolExecContext(ToolEnv{}, nil)
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("nil env.Ctx: %v, want canceled", ctx.Err())
	}
}

func TestTurn_ToolExecContext_AppQuitCancels(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.turn.Stream.Ctx = nil
	cancelLifetime(app)
	ctx := app.turn.ToolExecContext(toolEnv(app), nil)
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatalf("after App quit: %v, want canceled", ctx.Err())
	}
}

func TestTurn_ExecuteToolsCmd_EmptyBatchYieldsMsg(t *testing.T) {
	t.Parallel()
	tr := newTurn()
	pre := []tool.Result{{CallID: "1", ToolName: "write", Output: "permission denied", IsError: true}}
	out, cmd := tr.ExecuteToolsCmdWithResults(ToolEnv{Ctx: t.Context()}, nil, pre)
	if out.Kind != tueturn.OutcomeNone {
		t.Fatalf("Kind = %d, want None", out.Kind)
	}
	if cmd == nil {
		t.Fatal("empty batch must return a tueturn.ToolsExecutedMsg cmd")
	}
	msg := cmd()
	tm, ok := msg.(tueturn.ToolsExecutedMsg)
	if !ok || len(tm.Results) != 1 || !tm.Results[0].IsError {
		t.Fatalf("cmd = %#v", msg)
	}
}

type turnStubStreamTool struct {
	turnStubTool
}

func (s *turnStubStreamTool) RunStream(context.Context, json.RawMessage, tool.StreamIO) (string, error) {
	return s.out, nil
}

func TestTurn_ExecuteDuplicateBash_YieldsMsgNotNestedResults(t *testing.T) {
	t.Parallel()
	reg := tool.NewRegistry()
	reg.Register(&turnStubStreamTool{turnStubTool: turnStubTool{name: "bash", out: "ok"}})
	tr := newTurn()
	tr.ResetTrackers()
	call := llm.ToolCall{ID: "1", Name: "bash", Arguments: `{"command":"ls"}`}
	tr.CallCache.Remember(call.Name, json.RawMessage(call.Arguments))
	out, cmd := tr.ExecuteToolsCmd(ToolEnv{Ctx: t.Context(), Tools: reg}, []llm.ToolCall{call}, nil)
	if out.Kind == tueturn.OutcomeStreamBash {
		t.Fatal("duplicate bash must not take the PTY path")
	}
	if cmd == nil {
		t.Fatal("duplicate bash must return a tueturn.ToolsExecutedMsg cmd")
	}
	msg := cmd()
	tm, ok := msg.(tueturn.ToolsExecutedMsg)
	if !ok || len(tm.Results) != 1 || tm.Results[0].Output != tool.DuplicateCallMessage {
		t.Fatalf("cmd = %#v, want duplicate result", msg)
	}
}
