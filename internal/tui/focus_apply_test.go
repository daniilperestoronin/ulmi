package tui

import (
	"strings"
	"testing"
)

func TestApp_applyFocusOutcome_WritesNoticeAndBreadcrumb(t *testing.T) {
	app := New(streamBufMockProvider{}, "ollama/qwen3", nil)
	app.chat.SetSize(80, 20)
	got, _ := app.applyFocusOutcome(FocusOutcome{
		ParentNotice:     "⚠  Job missing",
		StatusBreadcrumb: "main › explore",
	})
	if !strings.Contains(got.chat.View(got.Theme()), "Job missing") {
		t.Fatal("applyFocusOutcome must write parent chat notice")
	}
	if got.status.FocusBreadcrumb != "main › explore" {
		t.Fatalf("breadcrumb = %q", got.status.FocusBreadcrumb)
	}
	got, _ = got.applyFocusOutcome(FocusOutcome{ClearBreadcrumb: true})
	if got.status.FocusBreadcrumb != "" {
		t.Fatal("ClearBreadcrumb must drop the status bar crumb")
	}
}
