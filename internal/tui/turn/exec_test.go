package turn_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tui/turn"
)

type execStubTool struct {
	name, desc, out string
}

func (s *execStubTool) Name() string            { return s.name }
func (s *execStubTool) Description() string     { return s.desc }
func (s *execStubTool) Schema() json.RawMessage { return json.RawMessage(`{"type":"object"}`) }
func (s *execStubTool) Run(context.Context, json.RawMessage) (string, error) {
	return s.out, nil
}

type execStreamTool struct {
	execStubTool
}

func (s *execStreamTool) RunStream(context.Context, json.RawMessage, tool.StreamIO) (string, error) {
	return s.out, nil
}

func TestTurn_BusyCancelBegin(t *testing.T) {
	t.Parallel()
	tr := turn.New()
	if tr.Busy() {
		t.Fatal("new Turn must not be busy")
	}
	tr.Begin()
	if !tr.Busy() {
		t.Fatal("Begin should mark the stream busy")
	}
	tr.Cancel() // Stop is nil until OpenStream
	tr.BeginTools()
	if !tr.Busy() {
		t.Fatal("BeginTools should mark the turn busy")
	}
	tr.EndTools()
	if tr.Busy() {
		t.Fatal("EndTools should clear busy")
	}
}

func TestTurn_ExecuteToolsCmd_RunsBatch(t *testing.T) {
	t.Parallel()
	reg := tool.NewRegistry()
	reg.Register(&execStubTool{name: "echo", desc: "echo", out: "hello"})
	tr := turn.New()
	tr.ResetTrackers()
	call := llm.ToolCall{ID: "1", Name: "echo", Arguments: `{}`}
	out, cmd := tr.ExecuteToolsCmd(turn.ToolEnv{Ctx: t.Context(), Tools: reg}, []llm.ToolCall{call}, nil)
	if out.Kind != turn.OutcomeNone {
		t.Fatalf("Kind = %d, want None", out.Kind)
	}
	if cmd == nil {
		t.Fatal("expected listen/timeout batch cmd")
	}
	listen := tr.ToolListenCmd()
	if listen == nil {
		t.Fatal("ToolListenCmd after batch start")
	}
	done := make(chan teaMsg, 1)
	go func() { done <- listen() }()
	select {
	case msg := <-done:
		tm, ok := msg.(turn.ToolsExecutedMsg)
		if !ok || len(tm.Results) != 1 || tm.Results[0].Output != "hello" {
			t.Fatalf("msg = %#v", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("tool batch did not complete")
	}
}

func TestTurn_ExecuteToolsCmd_StreamingBash(t *testing.T) {
	t.Parallel()
	reg := tool.NewRegistry()
	reg.Register(&execStreamTool{execStubTool: execStubTool{name: "bash", desc: "sh", out: "ok"}})
	tr := turn.New()
	tr.ResetTrackers()
	call := llm.ToolCall{ID: "1", Name: "bash", Arguments: `{"command":"ls"}`}
	out, cmd := tr.ExecuteToolsCmd(turn.ToolEnv{Ctx: t.Context(), Tools: reg}, []llm.ToolCall{call}, nil)
	if out.Kind != turn.OutcomeStreamBash {
		t.Fatalf("Kind = %d, want StreamBash", out.Kind)
	}
	if cmd != nil {
		t.Fatal("streaming bash must not start a silent batch")
	}
}

func TestTurn_ExecuteToolsCmdWithResults_Empty(t *testing.T) {
	t.Parallel()
	tr := turn.New()
	pre := []tool.Result{{CallID: "1", ToolName: "x", Output: "denied", IsError: true}}
	_, cmd := tr.ExecuteToolsCmdWithResults(turn.ToolEnv{Ctx: t.Context()}, nil, pre)
	if cmd == nil {
		t.Fatal("empty batch must return a cmd")
	}
	msg := cmd()
	tm, ok := msg.(turn.ToolsExecutedMsg)
	if !ok || len(tm.Results) != 1 {
		t.Fatalf("cmd = %#v", msg)
	}
}

func TestTurn_ToolListenCmd_Nil(t *testing.T) {
	t.Parallel()
	if turn.New().ToolListenCmd() != nil {
		t.Fatal("nil events must yield a nil listen cmd")
	}
}

func TestTurn_ToolSoftTimeoutCmd(t *testing.T) {
	t.Parallel()
	if turn.New().ToolSoftTimeoutCmd() == nil {
		t.Fatal("soft timeout cmd must be non-nil")
	}
}

func TestTurn_Cancel_OpenStream(t *testing.T) {
	t.Parallel()
	tr := turn.New()
	cmd := tr.OpenStream(t.Context(), &streamStubProvider{}, &llm.Request{})
	if cmd == nil {
		t.Fatal("OpenStream must return a cmd")
	}
	tr.Cancel()
	if tr.Stream == nil || tr.Stream.Ctx.Err() == nil {
		t.Fatal("Cancel should cancel the stream context")
	}
}

func TestTurn_Start_LogsAndAllocatesID(t *testing.T) {
	t.Parallel()
	tr := turn.New()
	cmd := tr.Start(t.Context(), &streamStubProvider{}, &llm.Request{})
	if cmd == nil {
		t.Fatal("Start must return a stream cmd")
	}
	if tr.ID == "" || tr.StartedAt.IsZero() {
		t.Fatal("Start should allocate turn ID and start time")
	}
	if !tr.Busy() {
		t.Fatal("Start should begin the stream")
	}
	tr.NoteEndErr(context.Canceled)
	tr.LogTurnEnd(t.Context(), llm.Usage{InputTokens: 1, OutputTokens: 2}, 0.01, 1)
	if !tr.EndLogged {
		t.Fatal("LogTurnEnd should mark the turn ended")
	}
}

func TestTurn_ExecuteToolsCmd_DuplicateBash(t *testing.T) {
	t.Parallel()
	reg := tool.NewRegistry()
	reg.Register(&execStreamTool{execStubTool: execStubTool{name: "bash", desc: "sh", out: "ok"}})
	tr := turn.New()
	tr.ResetTrackers()
	args := json.RawMessage(`{"command":"ls"}`)
	tr.CallCache.Remember("bash", args)
	call := llm.ToolCall{ID: "1", Name: "bash", Arguments: string(args)}
	out, cmd := tr.ExecuteToolsCmd(turn.ToolEnv{Ctx: t.Context(), Tools: reg}, []llm.ToolCall{call}, nil)
	if out.Kind == turn.OutcomeStreamBash {
		t.Fatal("duplicate bash must not take the PTY path")
	}
	if cmd == nil {
		t.Fatal("duplicate bash must return a results cmd")
	}
	msg := cmd()
	tm, ok := msg.(turn.ToolsExecutedMsg)
	if !ok || len(tm.Results) != 1 || tm.Results[0].Output != tool.DuplicateCallMessage {
		t.Fatalf("cmd = %#v", msg)
	}
}

type teaMsg any

type streamStubProvider struct{}

func (streamStubProvider) ID() string          { return "stub" }
func (streamStubProvider) SupportsTools() bool { return false }
func (streamStubProvider) Send(context.Context, *llm.Request) (*llm.Response, error) {
	return &llm.Response{Content: "ok"}, nil
}
func (streamStubProvider) Stream(context.Context, *llm.Request) (llm.StreamIterator, error) {
	return &emptyIter{}, nil
}

type emptyIter struct{}

func (*emptyIter) Next(context.Context) (llm.StreamEvent, error) {
	return llm.StreamEvent{Type: llm.EventDone}, nil
}
func (*emptyIter) Close() error { return nil }
