package tui

import "testing"

func TestApp_applyChromeOutcome_RestoresComposer(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.input.Blur()
	got, cmd := app.applyChromeOutcome(ChromeOutcome{RestoreComposer: true})
	if cmd == nil {
		t.Fatal("RestoreComposer must return input.Focus cmd")
	}
	_ = got
}
