package tui

import (
	"strings"
	"testing"
)

func TestApp_applyBashOutcome_SetsAndClearsInline(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	app.chat.AddMessage("user", "hi")
	got := app.applyBashOutcome(BashOutcome{InlineConfirm: "pty-confirm-line"})
	if !strings.Contains(got.chat.View(got.Theme()), "pty-confirm-line") {
		t.Fatal("applyBashOutcome must set the inline confirm string")
	}
	got = got.applyBashOutcome(BashOutcome{ClearInline: true})
	if strings.Contains(got.chat.View(got.Theme()), "pty-confirm-line") {
		t.Fatal("ClearInline must drop the confirm string")
	}
}
