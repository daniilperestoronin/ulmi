package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	tuibash "github.com/daniilperestoronin/ulmi/internal/tui/bash"
	tueturn "github.com/daniilperestoronin/ulmi/internal/tui/turn"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
)

func TestApp_applyTurnOutcome_TurnStop_Dequeues(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	app.turn.Stream.Streaming = true
	app.turn.Queue.Enqueue("follow-up")

	got, cmd := app.applyTurnOutcome(TurnOutcome{
		Kind:      tueturn.OutcomeTurnStop,
		Assistant: llm.Message{Role: llm.RoleAssistant, Content: "done"},
	})
	if got.turn.Stream.Streaming {
		t.Fatal("TurnStop must finish the stream")
	}
	if len(got.sess.History) != 1 || got.sess.History[0].Content != "done" {
		t.Fatalf("history = %+v", got.sess.History)
	}
	if cmd == nil {
		t.Fatal("TurnStop with a queued send must return a cmd")
	}
	if !cmdContainsSend(cmd, "follow-up") {
		t.Fatal("TurnStop must dequeue the next send")
	}
	if strings.Contains(got.chat.View(got.Theme()), "Compacting") {
		t.Fatal("queued send must skip auto-compact")
	}
}

func TestApp_applyTurnOutcome_Error_FinishesStream(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	app.turn.Stream.Streaming = true

	got, _ := app.applyTurnOutcome(TurnOutcome{
		Kind: tueturn.OutcomeError,
		Err:  errors.New("model requested tool calls but no tool registry is attached"),
	})
	if got.turn.Stream.Streaming {
		t.Fatal("Error must finish the stream")
	}
	if !strings.Contains(got.chat.View(got.Theme()), "no tool registry") {
		t.Fatalf("chat should mention the error, got:\n%s", got.chat.View(got.Theme()))
	}
}

func cmdContainsSend(cmd tea.Cmd, text string) bool {
	if cmd == nil {
		return false
	}
	found := false
	var walk func(tea.Cmd)
	walk = func(c tea.Cmd) {
		if c == nil || found {
			return
		}
		switch v := c().(type) {
		case composer.SendMsg:
			if v.Text == text {
				found = true
			}
		case tea.BatchMsg:
			for _, sub := range v {
				walk(sub)
			}
		}
	}
	walk(cmd)
	return found
}

func TestApp_applyOutcomeStreamBash_ConstructsTerminal(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	app.deps.tools = tool.NewRegistry()
	got, cmd := applyOutcomeStreamBash(app, TurnOutcome{
		Kind:     tueturn.OutcomeStreamBash,
		BashCall: llm.ToolCall{ID: "b1", Name: "bash", Arguments: `{"command":"echo hi"}`},
	})
	if got.bash.Terminal == nil {
		t.Fatal("App must construct TerminalModel")
	}
	if got.bash.Mode != tuibash.ModeAgent {
		t.Fatalf("mode = %v, want agent", got.bash.Mode)
	}
	if cmd == nil {
		t.Fatal("must return PTY listen cmd")
	}
}

func TestApp_applyTurnOutcome_NeedConfirm_OpensOverlay(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	got, cmd := app.applyTurnOutcome(TurnOutcome{
		Kind: tueturn.OutcomeNeedConfirm,
		Ask: []AskItem{{
			Call:    llm.ToolCall{ID: "1", Name: "bash", Arguments: `{"command":"ls"}`},
			Subject: "ls",
		}},
	})
	if cmd != nil {
		t.Fatal("NeedConfirm must wait, not start a batch")
	}
	if !got.overlay.ShowConfirm {
		t.Fatal("NeedConfirm must open the confirm overlay")
	}
}

func TestApp_applyTurnOutcome_StreamBash_ConstructsTerminal(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	app.deps.tools = tool.NewRegistry()
	got, cmd := app.applyTurnOutcome(TurnOutcome{
		Kind:     tueturn.OutcomeStreamBash,
		BashCall: llm.ToolCall{ID: "b1", Name: "bash", Arguments: `{"command":"echo hi"}`},
	})
	if got.bash.Terminal == nil {
		t.Fatal("StreamBash must construct TerminalModel")
	}
	if cmd == nil {
		t.Fatal("StreamBash must return a PTY listen cmd")
	}
}

func TestApp_applyTurnOutcome_ContinueStream_BeginsStream(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	got, cmd := app.applyTurnOutcome(TurnOutcome{
		Kind:    tueturn.OutcomeContinueStream,
		History: []llm.Message{{Role: llm.RoleUser, Content: "q"}},
		Reopen:  true,
	})
	if !got.turn.Stream.Streaming {
		t.Fatal("ContinueStream must mark the stream in flight")
	}
	if !got.status.Spinning {
		t.Fatal("ContinueStream must start the spinner")
	}
	if cmd == nil {
		t.Fatal("ContinueStream must return an open-stream cmd")
	}
	if len(got.sess.History) != 1 || got.sess.History[0].Content != "q" {
		t.Fatalf("history = %+v", got.sess.History)
	}
}

func TestApp_applyOutcomeNeedTools_FillsLabelsWhenEmpty(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	app.deps.tools = tool.NewRegistry()
	got, _ := applyOutcomeNeedTools(app, TurnOutcome{
		Kind:  tueturn.OutcomeNeedTools,
		Allow: []llm.ToolCall{{ID: "1", Name: "read", Arguments: `{"path":"x.go"}`}},
	})
	view := got.chat.View(got.Theme())
	if !strings.Contains(view, "read") {
		t.Fatalf("empty Labels must still render an invoke line, got:\n%s", view)
	}
}
