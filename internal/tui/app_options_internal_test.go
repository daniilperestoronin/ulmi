package tui

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
)

func TestWithTaskManager_DoesNotSetContext(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("app_options.go")
	if err != nil {
		t.Fatalf("read app_options.go: %v", err)
	}
	text := string(data)
	if strings.Contains(text, "SetContext") {
		t.Fatal("WithTaskManager / syncSubagentSession must not call SetContext")
	}
	if !strings.Contains(text, "SetLogAttrs") {
		t.Fatal("WithTaskManager must call SetLogAttrs")
	}
}

func TestApp_bridgeTaskEvents_ExitsOnCancel(t *testing.T) {
	t.Parallel()
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	src := make(chan taskmgr.Event)
	dst := make(chan tea.Msg) // unbuffered; no receiver, so send would block forever
	done := make(chan struct{})
	go func() {
		defer close(done)
		proj.BridgeTaskEvents(app.Context(), src, dst)
	}()

	select {
	case src <- taskmgr.Event{Kind: "started"}:
	case <-time.After(2 * time.Second):
		t.Fatal("could not enqueue a task event")
	}

	cancelLifetime(app)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("bridgeTaskEvents did not exit after App context cancel")
	}
}

func TestApp_bridgeTaskEvents_ClosesDstWhenSrcCloses(t *testing.T) {
	t.Parallel()
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	src := make(chan taskmgr.Event)
	dst := make(chan tea.Msg, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		proj.BridgeTaskEvents(app.Context(), src, dst)
	}()
	close(src)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("bridgeTaskEvents did not exit after src close")
	}
	select {
	case _, ok := <-dst:
		if ok {
			t.Fatal("dst should be closed")
		}
	case <-time.After(time.Second):
		t.Fatal("dst was not closed")
	}
}
