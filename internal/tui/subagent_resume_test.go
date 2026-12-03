package tui

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	tuichat "github.com/daniilperestoronin/ulmi/internal/tui/ui/chat"
)

func TestTryDeliverSubagentResume_IdleStartsStream(t *testing.T) {
	app := New(nil, "test/model", nil)
	app.sess.History = []llm.Message{{Role: llm.RoleUser, Content: "delete files"}}
	app = queueSubagentResume(app, tuichat.FormatSubagentWaveNotify([]tuichat.SubagentLiveEntry{
		{ID: "abc12345", Agent: "bash-runner", Status: "done", Result: "ok"},
	}))

	app, cmd, ok := tryDeliverSubagentResume(app)
	if !ok || cmd == nil {
		t.Fatalf("ok=%v cmd=%v", ok, cmd != nil)
	}
	if !app.turn.Stream.Streaming {
		t.Fatal("expected streaming after resume")
	}
	if app.turn.PendingSubagentResume != "" {
		t.Fatal("pending should be cleared")
	}
	last := app.sess.History[len(app.sess.History)-1]
	if last.Role != llm.RoleUser || !strings.Contains(last.Content, "bash-runner") {
		t.Fatalf("history last = %#v", last)
	}
}

func TestTryDeliverSubagentResume_BusyDefers(t *testing.T) {
	app := New(nil, "test/model", nil)
	app.turn.Stream.Streaming = true
	app = queueSubagentResume(app, "wave done")
	_, cmd, ok := tryDeliverSubagentResume(app)
	if ok || cmd != nil {
		t.Fatal("should defer while streaming")
	}
	if app.turn.PendingSubagentResume != "wave done" {
		t.Fatalf("pending = %q", app.turn.PendingSubagentResume)
	}
}

func TestClearSubagentResume_OnUserPrompt(t *testing.T) {
	app := New(nil, "test/model", nil)
	app = queueSubagentResume(app, "wave done")
	app = clearSubagentResume(app)
	if app.turn.PendingSubagentResume != "" {
		t.Fatal("expected cleared")
	}
}
