package turn

import (
	"context"
	"errors"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestOutcomeKind_DistinctAndZero(t *testing.T) {
	t.Parallel()

	if OutcomeNone != 0 {
		t.Fatalf("OutcomeNone = %d, want 0", OutcomeNone)
	}
	kinds := []OutcomeKind{
		OutcomeNone,
		OutcomeNeedConfirm,
		OutcomeNeedTools,
		OutcomeStreamBash,
		OutcomeTurnStop,
		OutcomeError,
		OutcomeContinueStream,
	}
	seen := make(map[OutcomeKind]struct{}, len(kinds))
	for _, k := range kinds {
		if _, ok := seen[k]; ok {
			t.Fatalf("duplicate OutcomeKind %d", k)
		}
		seen[k] = struct{}{}
	}
}

func TestOutcome_FieldsPerKind(t *testing.T) {
	t.Parallel()

	call := llm.ToolCall{ID: "1", Name: "bash"}
	denied := tool.Result{CallID: "1", ToolName: "write", IsError: true}
	hist := []llm.Message{{Role: llm.RoleUser, Content: "hi"}}
	asst := llm.Message{Role: llm.RoleAssistant, Content: "done"}

	tests := []struct {
		name string
		out  Outcome
		kind OutcomeKind
		ok   func(Outcome) bool
	}{
		{
			name: "need confirm uses ask allow denied",
			out: Outcome{
				Kind:   OutcomeNeedConfirm,
				Allow:  []llm.ToolCall{call},
				Ask:    []AskItem{{Call: call, Subject: "ls"}},
				Denied: []tool.Result{denied},
				Calls:  []llm.ToolCall{call},
			},
			kind: OutcomeNeedConfirm,
			ok: func(o Outcome) bool {
				return len(o.Ask) == 1 && len(o.Allow) == 1 && len(o.Denied) == 1
			},
		},
		{
			name: "need tools uses labels not chat",
			out: Outcome{
				Kind:   OutcomeNeedTools,
				Allow:  []llm.ToolCall{call},
				Denied: []tool.Result{denied},
				Calls:  []llm.ToolCall{call},
				Labels: []string{"→ bash"},
			},
			kind: OutcomeNeedTools,
			ok:   func(o Outcome) bool { return len(o.Labels) == 1 && o.BashCall.ID == "" },
		},
		{
			name: "stream bash is not a need-tools flag",
			out: Outcome{
				Kind:       OutcomeStreamBash,
				BashCall:   call,
				BashOthers: []llm.ToolCall{{ID: "2", Name: "read"}},
				BashPre:    []tool.Result{denied},
				BashOrig:   []llm.ToolCall{call},
				Labels:     []string{"→ bash"},
			},
			kind: OutcomeStreamBash,
			ok:   func(o Outcome) bool { return o.BashCall.Name == "bash" && o.Kind != OutcomeNeedTools },
		},
		{
			name: "turn stop carries assistant and history",
			out: Outcome{
				Kind:      OutcomeTurnStop,
				Assistant: asst,
				History:   hist,
			},
			kind: OutcomeTurnStop,
			ok:   func(o Outcome) bool { return o.Assistant.Content == "done" && len(o.History) == 1 },
		},
		{
			name: "error carries err only",
			out:  Outcome{Kind: OutcomeError, Err: errors.New("no tool registry")},
			kind: OutcomeError,
			ok:   func(o Outcome) bool { return o.Err != nil && !o.Reopen },
		},
		{
			name: "continue stream returns history",
			out: Outcome{
				Kind:    OutcomeContinueStream,
				History: hist,
				Reopen:  true,
			},
			kind: OutcomeContinueStream,
			ok:   func(o Outcome) bool { return o.Reopen && len(o.History) == 1 },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.out.Kind != tt.kind {
				t.Fatalf("Kind = %d, want %d", tt.out.Kind, tt.kind)
			}
			if !tt.ok(tt.out) {
				t.Fatalf("fields not valid for %d: %+v", tt.kind, tt.out)
			}
		})
	}
}

func TestStreamDoneInput_ToolsDoneInput_ZeroUseful(t *testing.T) {
	t.Parallel()

	var in StreamDoneInput
	if in.ToolsAttached || in.WrapUp || in.AssistantText != "" {
		t.Fatal("zero StreamDoneInput must be empty")
	}
	var tools ToolsDoneInput
	if tools.History != nil || tools.Results != nil {
		t.Fatal("zero ToolsDoneInput must be empty slices")
	}
	var env ToolEnv
	if env.Ctx != nil || env.Tools != nil || env.Snapshot != nil {
		t.Fatal("zero ToolEnv must have nil ctx and deps")
	}
}

func TestNewToolEnv_UsesStreamCtx(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	env := NewToolEnv(ctx, context.TODO(), "/ws", nil, nil)
	if env.Ctx != ctx || env.Workspace != "/ws" {
		t.Fatalf("env=%+v", env)
	}
}

func TestRestoreAllowedTools(t *testing.T) {
	t.Parallel()
	cur := []string{"a"}
	got, ok := RestoreAllowedTools(cur, []string{"b"}, false, false)
	if ok || got[0] != "a" {
		t.Fatalf("unchanged got=%v ok=%v", got, ok)
	}
	got, ok = RestoreAllowedTools(cur, []string{"b"}, true, true)
	if !ok || got != nil {
		t.Fatalf("wasNil got=%v ok=%v", got, ok)
	}
	got, ok = RestoreAllowedTools(cur, []string{"b"}, false, true)
	if !ok || len(got) != 1 || got[0] != "b" {
		t.Fatalf("restore got=%v ok=%v", got, ok)
	}
}
