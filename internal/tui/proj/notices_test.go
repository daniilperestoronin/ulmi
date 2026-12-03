package proj

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestClassifyBusy_IdlePasses(t *testing.T) {
	t.Parallel()
	if ClassifyBusy(false, "hi", "hi", false, false, nil) != BusyPass {
		t.Fatal("idle must pass")
	}
}

func TestClassifyBusy_RejectSlash(t *testing.T) {
	t.Parallel()
	if ClassifyBusy(true, "/foo", "/foo", false, true, nil) != BusyRejectSlash {
		t.Fatal("busy slash must reject")
	}
}

func TestClassifyBusy_Queue(t *testing.T) {
	t.Parallel()
	if ClassifyBusy(true, "hello", "hello", false, true, nil) != BusyQueue {
		t.Fatal("busy prompt must queue")
	}
}

func TestDeniedLine(t *testing.T) {
	t.Parallel()
	got := DeniedLine(tool.Result{ToolName: "write"})
	if got != "⊘ write: permission denied" {
		t.Fatalf("got %q", got)
	}
}

func TestStripAssistantMarkup(t *testing.T) {
	t.Parallel()
	if _, ok := StripAssistantMarkup("plain", ""); ok {
		t.Fatal("empty clean must not replace")
	}
	got, ok := StripAssistantMarkup("<tool_call>x", "hi")
	if !ok || got != "hi" {
		t.Fatalf("got %q ok=%v", got, ok)
	}
}

func TestIsBatchLine(t *testing.T) {
	t.Parallel()
	if !IsBatchLine("  /batch explore do it") || IsBatchLine("/help") {
		t.Fatal("batch line")
	}
}
