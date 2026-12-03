package tui

import (
	"strings"
	"testing"
)

func TestApp_ApplyPermOutcome_WritesChatNotices(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	a, _ := app.applyPermOutcome(PermOutcome{Notices: []string{"✓ saved"}})
	if !strings.Contains(a.chat.View(a.Theme()), "saved") {
		t.Fatal("applyPermOutcome must write chat notices")
	}
}
