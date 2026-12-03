package taskmgr_test

import (
	"context"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
)

func TestTranscript_AppendAndPeek(t *testing.T) {
	tr := taskmgr.NewTranscript()
	tr.Append(taskmgr.EntryToolInvoke, "read main.go")
	tr.Append(taskmgr.EntryToolResult, "✓ read main.go")
	tr.Append(taskmgr.EntryAssistant, "done")

	peek := tr.PeekLines(2)
	if len(peek) != 2 {
		t.Fatalf("peek len = %d, want 2", len(peek))
	}
	if !strings.Contains(peek[0], "read main.go") {
		t.Errorf("first peek line = %q", peek[0])
	}
	if !strings.Contains(peek[1], "done") {
		t.Errorf("second peek line = %q", peek[1])
	}
}

func TestTranscript_JSONRoundTrip(t *testing.T) {
	tr := taskmgr.NewTranscript()
	tr.Append(taskmgr.EntryUser, "fix tests")
	tr.Append(taskmgr.EntryProgress, "starting · explore")

	raw, err := tr.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON: %v", err)
	}
	restored, err := taskmgr.FromJSON(raw)
	if err != nil {
		t.Fatalf("FromJSON: %v", err)
	}
	if restored.Len() != 2 {
		t.Fatalf("len = %d, want 2", restored.Len())
	}
	entries := restored.Entries()
	if entries[0].Kind != taskmgr.EntryUser || entries[0].Text != "fix tests" {
		t.Errorf("entry[0] = %+v", entries[0])
	}
}

func TestTranscript_AppendEntry_PersistsBodyAndIsError(t *testing.T) {
	tr := taskmgr.NewTranscript()
	tr.AppendEntry(taskmgr.TranscriptEntry{
		Kind:    taskmgr.EntryToolResult,
		Text:    "✓ bash",
		Body:    "hello\nworld",
		IsError: false,
	})
	tr.AppendEntry(taskmgr.TranscriptEntry{
		Kind:    taskmgr.EntryToolResult,
		Text:    "⚠ read",
		Body:    "not found",
		IsError: true,
	})
	raw, err := tr.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON: %v", err)
	}
	restored, err := taskmgr.FromJSON(raw)
	if err != nil {
		t.Fatalf("FromJSON: %v", err)
	}
	entries := restored.Entries()
	if len(entries) != 2 {
		t.Fatalf("len = %d", len(entries))
	}
	if entries[0].Body != "hello\nworld" || entries[0].IsError {
		t.Errorf("entry[0] = %+v", entries[0])
	}
	if entries[1].Body != "not found" || !entries[1].IsError {
		t.Errorf("entry[1] = %+v", entries[1])
	}
}

func TestFormatToolResultChatContent(t *testing.T) {
	t.Parallel()
	got := taskmgr.FormatToolResultChatContent(taskmgr.TranscriptEntry{
		Text: "✓ bash", Body: "ls output",
	})
	if got != "✓ bash:\nls output" {
		t.Fatalf("got %q", got)
	}
}

func TestLimitTranscriptBody_HeadTail(t *testing.T) {
	t.Parallel()
	big := strings.Repeat("a", taskmgr.DefaultTranscriptBodyBytes+1000)
	got := taskmgr.LimitTranscriptBody(big)
	if len(got) > taskmgr.DefaultTranscriptBodyBytes+200 {
		t.Fatalf("len = %d, still too large", len(got))
	}
	if !strings.Contains(got, "omitted") {
		t.Fatalf("expected truncation marker, got len=%d", len(got))
	}
}

func TestReportTranscript_InvokesFunc(t *testing.T) {
	var got taskmgr.TranscriptEntry
	ctx := taskmgr.WithTranscript(context.Background(), func(e taskmgr.TranscriptEntry) {
		got = e
	})
	taskmgr.ReportTranscript(ctx, taskmgr.EntryToolInvoke, "bash go test")
	if got.Kind != taskmgr.EntryToolInvoke || got.Text != "bash go test" {
		t.Errorf("got = %+v", got)
	}
}

func TestReportTranscript_NilSafe(_ *testing.T) {
	taskmgr.ReportTranscript(context.Background(), taskmgr.EntryUser, "hi")
	taskmgr.ReportTranscript(context.Background(), taskmgr.EntryUser, "")
}

func TestDisplayLines_FormatsKinds(t *testing.T) {
	lines := taskmgr.DisplayLines([]taskmgr.TranscriptEntry{
		{Kind: taskmgr.EntryToolInvoke, Text: "read"},
		{Kind: taskmgr.EntryUser, Text: "hi"},
	})
	if len(lines) != 2 || lines[0] != "⚒ read" || lines[1] != "> hi" {
		t.Errorf("lines = %v", lines)
	}
}

func TestFromJSON_Empty(t *testing.T) {
	tr, err := taskmgr.FromJSON("")
	if err != nil {
		t.Fatalf("FromJSON: %v", err)
	}
	if tr.Len() != 0 {
		t.Fatalf("len = %d", tr.Len())
	}
}
