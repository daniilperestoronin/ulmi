package tui

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/slash"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
)

func TestFormatTaskToolLabel_Rich(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{
		"agent":       "implementer",
		"description": "grade-test",
		"grade":       true,
	})
	call := llm.ToolCall{Name: "task", Arguments: string(raw)}
	got := proj.FormatTaskToolLabel(call)
	for _, want := range []string{"implementer", "grade-test", "grade", "bg"} {
		if !strings.Contains(got, want) {
			t.Errorf("label = %q, want substring %q", got, want)
		}
	}
}

func TestApplyTaskDefaults_GradeForcesBackground(t *testing.T) {
	p := taskParams{Grade: true}
	proj.ApplyTaskDefaults(&p)
	if !p.Background {
		t.Fatal("grade should default to background")
	}
}

func TestApplyTaskDefaults_WaitForcesForeground(t *testing.T) {
	p := taskParams{Wait: true, Grade: true}
	proj.ApplyTaskDefaults(&p)
	if p.Background {
		t.Fatal("wait:true should force foreground even with grade")
	}
}

func TestApplyTaskDefaults_PlainTaskBackground(t *testing.T) {
	p := taskParams{Agent: "explore"}
	proj.ApplyTaskDefaults(&p)
	if !p.Background {
		t.Fatal("plain task should default to background")
	}
}

func TestBuildToolInvokeLabels_CollapsesMultipleTasks(t *testing.T) {
	raw, _ := json.Marshal(map[string]string{"agent": "explore", "prompt": "a"})
	calls := []llm.ToolCall{
		{Name: "task", Arguments: string(raw)},
		{Name: "task", Arguments: string(raw)},
		{Name: "read", Arguments: `{"path":"x.go"}`},
	}
	labels := proj.BuildToolInvokeLabels(calls)
	if len(labels) != 2 {
		t.Fatalf("labels = %v", labels)
	}
	if !strings.Contains(labels[0], "2 sub-agents") {
		t.Errorf("expected collapsed summary, got %q", labels[0])
	}
}

func TestShouldQueueUserMessage(t *testing.T) {
	if !proj.ShouldQueueUserMessage(true, false, false) {
		t.Fatal("streaming should queue")
	}
	if !proj.ShouldQueueUserMessage(false, true, false) {
		t.Fatal("toolRunning should queue")
	}
	if !proj.ShouldQueueUserMessage(false, false, true) {
		t.Fatal("toolRunningSoft should queue")
	}
	if proj.ShouldQueueUserMessage(false, false, false) {
		t.Fatal("idle should not queue")
	}
}

func TestSlashAllowedWhileBusy(t *testing.T) {
	reg := slash.NewRegistry(nil)
	if proj.IsBusySafeSlash("hello", reg) {
		t.Fatal("plain text is not busy-safe")
	}
	if proj.IsBusySafeSlash("/new", reg) {
		t.Fatal("/new should not run during stream")
	}
	if !proj.IsBusySafeSlash("/tasks", reg) {
		t.Fatal("/tasks should be available while busy")
	}
	if !proj.IsBusySafeSlash("/ps", reg) {
		t.Fatal("/ps should be available while busy")
	}
	if !proj.IsBusySafeSlash("/shells", reg) {
		t.Fatal("/shells should be available while busy")
	}
	if !proj.IsBusySafeSlash("/subagents", reg) {
		t.Fatal("/subagents alias should be available while busy")
	}
	if !proj.IsBusySafeSlash("/bg", reg) {
		t.Fatal("/bg alias should be available while busy")
	}
	if !proj.IsBusySafeSlash("/help", reg) {
		t.Fatal("/help should be available while busy")
	}
	if !proj.IsBusySafeSlash("/status", reg) {
		t.Fatal("/status should be available while busy")
	}
	if !proj.IsBusySafeSlash("/context", reg) {
		t.Fatal("/context should be available while busy")
	}
	if !proj.IsBusySafeSlash("/usage", reg) {
		t.Fatal("/usage should be available while busy")
	}
	if !proj.IsBusySafeSlash("/cost", reg) {
		t.Fatal("/cost alias should be available while busy")
	}
	if !proj.IsBusySafeSlash("/copy", reg) {
		t.Fatal("/copy should be available while busy")
	}
}
