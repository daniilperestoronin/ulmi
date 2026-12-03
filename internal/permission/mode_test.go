package permission_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/permission"
)

func TestEvaluate_PlanMode_HardDeniesMutations(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{
		Edit: "allow",
		Bash: "allow",
		Rules: []config.PermissionRule{
			{Pattern: "**/*.go", Edit: "allow"},
		},
	}, nil)
	eval.SetMode(permission.ModePlan)

	for _, tool := range []string{"edit", "write", "delete", "patch", "bash", "task"} {
		if got := eval.Evaluate(tool, "main.go"); got != permission.Deny {
			t.Errorf("%s in plan mode: want Deny, got %v", tool, got)
		}
	}
	if got := eval.Evaluate("read", "main.go"); got != permission.Allow {
		t.Errorf("read in plan mode: want Allow, got %v", got)
	}
	// Network/question tools are not hard-denied in plan mode (subject to policy).
	if got := eval.Evaluate("question", ""); got != permission.Allow {
		t.Errorf("question in plan mode: want Allow, got %v", got)
	}
	if got := eval.Evaluate("webfetch", "https://example.com"); got != permission.Ask {
		t.Errorf("webfetch in plan mode: want Ask, got %v", got)
	}
}

func TestEvaluate_AskMode_HardDeniesMutations(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{Edit: "allow"}, nil)
	eval.SetMode(permission.ModeAsk)
	if got := eval.Evaluate("write", "x.go"); got != permission.Deny {
		t.Errorf("write in ask mode: want Deny, got %v", got)
	}
}

func TestEvaluate_AcceptEdits_AllowsEditTools(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{Edit: "ask", Bash: "ask"}, nil)
	eval.SetPreset(permission.PresetAcceptEdits)

	if got := eval.Evaluate("edit", "main.go"); got != permission.Allow {
		t.Errorf("edit with accept_edits: want Allow, got %v", got)
	}
	if got := eval.Evaluate("bash", "ls"); got != permission.Ask {
		t.Errorf("bash with accept_edits: want Ask, got %v", got)
	}
}

func TestEvaluate_DontAsk_TurnsAskIntoDeny(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{}, nil) // bash default Ask
	eval.SetPreset(permission.PresetDontAsk)
	if got := eval.Evaluate("bash", "ls"); got != permission.Deny {
		t.Errorf("bash with dont_ask: want Deny, got %v", got)
	}
}

func TestEvaluate_AcceptEdits_RuleDenyStillWins(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{
		Rules: []config.PermissionRule{
			{Pattern: "/etc/**", Edit: "deny"},
		},
	}, nil)
	eval.SetPreset(permission.PresetAcceptEdits)
	if got := eval.Evaluate("edit", "/etc/passwd"); got != permission.Deny {
		t.Errorf("deny rule should beat accept_edits: got %v", got)
	}
}

func TestCycleSessionMode(t *testing.T) {
	m := permission.ModeBuild
	m = permission.CycleSessionMode(m)
	if m != permission.ModePlan {
		t.Fatalf("got %q", m)
	}
	m = permission.CycleSessionMode(m)
	if m != permission.ModeAsk {
		t.Fatalf("got %q", m)
	}
	m = permission.CycleSessionMode(m)
	if m != permission.ModeBuild {
		t.Fatalf("got %q", m)
	}
}

func TestParseSessionMode(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want permission.SessionMode
	}{
		{"build", permission.ModeBuild},
		{"agent", permission.ModeBuild}, // legacy alias
		{"plan", permission.ModePlan},
		{"ask", permission.ModeAsk},
		{"", permission.ModeBuild},
		{"unknown", permission.ModeBuild},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()
			if got := permission.ParseSessionMode(tt.in); got != tt.want {
				t.Errorf("ParseSessionMode(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestMergePermPolicyWithTools(t *testing.T) {
	eval := permission.MergePermPolicyWithTools(
		config.PermissionsConfig{Bash: "deny"},
		config.PermissionsConfig{},
		map[string]string{"bash": "allow"},
	)
	if got := eval.Evaluate("bash", "echo hi"); got != permission.Allow {
		t.Errorf("agent tools map should allow bash: got %v", got)
	}
}

func TestMergePermPolicy_MergesToolsMap(t *testing.T) {
	eval := permission.MergePermPolicy(
		config.PermissionsConfig{
			Tools: map[string]string{"read": "allow", "write": "ask"},
		},
		config.PermissionsConfig{
			Tools: map[string]string{"write": "deny"},
		},
	)
	if got := eval.Evaluate("read", "x.go"); got != permission.Allow {
		t.Errorf("read from global tools: want Allow, got %v", got)
	}
	if got := eval.Evaluate("write", "x.go"); got != permission.Deny {
		t.Errorf("write from agent tools: want Deny, got %v", got)
	}
}
