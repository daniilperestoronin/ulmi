package tui

import (
	"strings"
	"testing"

	tueturn "github.com/daniilperestoronin/ulmi/internal/tui/turn"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
)

func TestApp_HandleToolResults_StopsAtMaxLoops(t *testing.T) {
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
		t.Fatalf("Round = %d, want 3", got.turn.Stream.AgentLoop.Round)
	}
	view := got.chat.View(got.Theme())
	if !strings.Contains(view, "iterations") {
		t.Fatalf("chat should mention the loop cap, got:\n%s", view)
	}
}

func TestApp_HandleStreamDone_MissingToolsIsError(t *testing.T) {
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
		t.Fatal("must finish the stream when tools are requested without a registry")
	}
	view := got.chat.View(got.Theme())
	if !strings.Contains(view, "no tool registry") {
		t.Fatalf("chat should mention the missing registry, got:\n%s", view)
	}
}
