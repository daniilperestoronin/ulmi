package permission

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

// ── ParseLevel ────────────────────────────────────────────────────────────────

func TestParseLevel(t *testing.T) {
	cases := []struct {
		in   string
		want Level
	}{
		{"allow", Allow},
		{"ALLOW", Allow},
		{"Allow", Allow},
		{"deny", Deny},
		{"DENY", Deny},
		{"ask", Ask},
		{"ASK", Ask},
		{"", Ask},
		{"unknown", Ask},
		{"  allow  ", Allow},
	}
	for _, tc := range cases {
		got := ParseLevel(tc.in)
		if got != tc.want {
			t.Errorf("ParseLevel(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestLevelString(t *testing.T) {
	if Allow.String() != "allow" {
		t.Errorf("Allow.String() = %q", Allow.String())
	}
	if Ask.String() != "ask" {
		t.Errorf("Ask.String() = %q", Ask.String())
	}
	if Deny.String() != "deny" {
		t.Errorf("Deny.String() = %q", Deny.String())
	}
}

// ── Default level ─────────────────────────────────────────────────────────────

func TestDefault_BashRequiresAsk(t *testing.T) {
	eval := New(config.PermissionsConfig{}, nil)
	if got := eval.Evaluate("bash", "echo hello"); got != Ask {
		t.Errorf("bash default: want Ask, got %v", got)
	}
}

func TestDefault_MutatingToolsAsk(t *testing.T) {
	eval := New(config.PermissionsConfig{}, nil)
	for _, tool := range []string{"write", "edit", "delete", "patch"} {
		got := eval.Evaluate(tool, "/some/path")
		if got != Ask {
			t.Errorf("%s default: want Ask, got %v", tool, got)
		}
	}
}

func TestDefault_ReadOnlyToolsAllow(t *testing.T) {
	eval := New(config.PermissionsConfig{}, nil)
	for _, tool := range []string{"read", "glob", "grep", "list"} {
		got := eval.Evaluate(tool, "/some/path")
		if got != Allow {
			t.Errorf("%s default: want Allow, got %v", tool, got)
		}
	}
}

// ── Global level ──────────────────────────────────────────────────────────────

func TestGlobal_BashAllow(t *testing.T) {
	eval := New(config.PermissionsConfig{Bash: "allow"}, nil)
	if got := eval.Evaluate("bash", "echo hi"); got != Allow {
		t.Errorf("bash global allow: want Allow, got %v", got)
	}
}

func TestGlobal_BashDeny(t *testing.T) {
	eval := New(config.PermissionsConfig{Bash: "deny"}, nil)
	if got := eval.Evaluate("bash", "ls"); got != Deny {
		t.Errorf("bash global deny: want Deny, got %v", got)
	}
}

func TestGlobal_EditDeny(t *testing.T) {
	eval := New(config.PermissionsConfig{Edit: "deny"}, nil)
	for _, tool := range []string{"write", "edit", "delete"} {
		got := eval.Evaluate(tool, "/tmp/file")
		if got != Deny {
			t.Errorf("%s global edit deny: want Deny, got %v", tool, got)
		}
	}
}

func TestGlobal_EditAsk(t *testing.T) {
	eval := New(config.PermissionsConfig{Edit: "ask"}, nil)
	if got := eval.Evaluate("edit", "/tmp/file"); got != Ask {
		t.Errorf("edit global ask: want Ask, got %v", got)
	}
}

func TestGlobal_EditCategory_DoesNotApplyToRead(t *testing.T) {
	eval := New(config.PermissionsConfig{Edit: "deny"}, nil)
	if got := eval.Evaluate("read", "/tmp/file"); got != Allow {
		t.Errorf("read should not use edit category: want Allow, got %v", got)
	}
}

func TestGlobal_ToolsMap_OverridesCategory(t *testing.T) {
	eval := New(config.PermissionsConfig{
		Edit:  "deny",
		Bash:  "deny",
		Tools: map[string]string{"write": "allow", "bash": "ask"},
	}, nil)
	if got := eval.Evaluate("write", "/tmp/file"); got != Allow {
		t.Errorf("tools.write allow: want Allow, got %v", got)
	}
	if got := eval.Evaluate("edit", "/tmp/file"); got != Deny {
		t.Errorf("edit falls to category deny: want Deny, got %v", got)
	}
	if got := eval.Evaluate("bash", "ls"); got != Ask {
		t.Errorf("tools.bash ask: want Ask, got %v", got)
	}
}

func TestEffectiveToolLevel(t *testing.T) {
	cfg := config.PermissionsConfig{
		Edit:  "ask",
		Tools: map[string]string{"read": "deny"},
	}
	if got := EffectiveToolLevel(cfg, "read"); got != "deny" {
		t.Errorf("read: want deny, got %q", got)
	}
	if got := EffectiveToolLevel(cfg, "write"); got != "ask" {
		t.Errorf("write: want ask, got %q", got)
	}
	if got := EffectiveToolLevel(cfg, "glob"); got != "allow" {
		t.Errorf("glob: want allow, got %q", got)
	}
}

func TestEffectiveToolLevel_EmptyConfigMutatingAsk(t *testing.T) {
	cfg := config.PermissionsConfig{}
	for _, name := range []string{"write", "edit", "delete", "patch"} {
		if got := EffectiveToolLevel(cfg, name); got != "ask" {
			t.Errorf("%s: want ask, got %q", name, got)
		}
	}
	if got := EffectiveToolLevel(cfg, "read"); got != "allow" {
		t.Errorf("read: want allow, got %q", got)
	}
}

func TestEffectiveToolLevel_WriteAllowOverride(t *testing.T) {
	cfg := config.PermissionsConfig{Tools: map[string]string{"write": "allow"}}
	if got := EffectiveToolLevel(cfg, "write"); got != "allow" {
		t.Errorf("tools.write allow: want allow, got %q", got)
	}
	if got := EffectiveToolLevel(cfg, "edit"); got != "ask" {
		t.Errorf("edit still default ask: want ask, got %q", got)
	}
}

// ── Agent tools level ─────────────────────────────────────────────────────────

func TestAgentTools_OverridesGlobal(t *testing.T) {
	// Global says deny, but agent tools override to allow for "bash".
	eval := New(
		config.PermissionsConfig{Bash: "deny"},
		map[string]string{"bash": "allow"},
	)
	if got := eval.Evaluate("bash", "echo hi"); got != Allow {
		t.Errorf("agent tools override global: want Allow, got %v", got)
	}
}

func TestAgentTools_DenySpecificTool(t *testing.T) {
	eval := New(
		config.PermissionsConfig{},
		map[string]string{"write": "deny"},
	)
	if got := eval.Evaluate("write", "/tmp/file"); got != Deny {
		t.Errorf("agent tools deny write: want Deny, got %v", got)
	}
	// Other tools should still use defaults.
	if got := eval.Evaluate("read", "/tmp/file"); got != Allow {
		t.Errorf("read should still be Allow: got %v", got)
	}
}

// ── Rules level ───────────────────────────────────────────────────────────────

func TestRules_FirstMatchWins(t *testing.T) {
	eval := New(config.PermissionsConfig{
		Rules: []config.PermissionRule{
			{Pattern: "rm *", Bash: "deny"},
			{Pattern: "rm *", Bash: "allow"}, // should never be reached
		},
	}, nil)
	if got := eval.Evaluate("bash", "rm -rf /tmp"); got != Deny {
		t.Errorf("first rule should win: want Deny, got %v", got)
	}
}

func TestRules_PatternMatchBashCommand(t *testing.T) {
	eval := New(config.PermissionsConfig{
		Rules: []config.PermissionRule{
			{Pattern: "rm -rf", Bash: "deny"},
		},
	}, nil)
	if got := eval.Evaluate("bash", "rm -rf /important"); got != Deny {
		t.Errorf("rm -rf command rule: want Deny, got %v", got)
	}
}

func TestRules_PatternMatchGlob(t *testing.T) {
	eval := New(config.PermissionsConfig{
		Rules: []config.PermissionRule{
			{Pattern: "*.go", Edit: "ask"},
		},
	}, nil)
	if got := eval.Evaluate("edit", "main.go"); got != Ask {
		t.Errorf("*.go rule: want Ask, got %v", got)
	}
	// Non-matching file should fall through to default.
	if got := eval.Evaluate("edit", "config.yaml"); got != Ask {
		t.Errorf("config.yaml should use default Ask, got %v", got)
	}
	// edit category on rules must not gate read.
	if got := eval.Evaluate("read", "main.go"); got != Allow {
		t.Errorf("read on *.go should not use edit rule: want Allow, got %v", got)
	}
}

func TestRules_ToolsMap(t *testing.T) {
	eval := New(config.PermissionsConfig{
		Rules: []config.PermissionRule{
			{
				Pattern: "*.env",
				Tools:   map[string]string{"read": "deny", "edit": "deny"},
			},
		},
	}, nil)
	if got := eval.Evaluate("read", ".env"); got != Deny {
		t.Errorf("read .env: want Deny, got %v", got)
	}
	if got := eval.Evaluate("edit", ".env"); got != Deny {
		t.Errorf("edit .env: want Deny, got %v", got)
	}
	if got := eval.Evaluate("read", "main.go"); got != Allow {
		t.Errorf("read main.go: want Allow, got %v", got)
	}
}

func TestRules_DoubleStarGlob(t *testing.T) {
	eval := New(config.PermissionsConfig{
		Rules: []config.PermissionRule{
			{Pattern: "internal/**/*.go", Edit: "deny"},
		},
	}, nil)
	if got := eval.Evaluate("edit", "internal/tool/tool.go"); got != Deny {
		t.Errorf("internal/**/*.go rule: want Deny, got %v", got)
	}
	if got := eval.Evaluate("edit", "main.go"); got != Ask {
		t.Errorf("main.go should use default Ask, got %v", got)
	}
}

func TestRules_ToolNameMatch(t *testing.T) {
	// Pattern matching the tool name itself, not just the subject.
	eval := New(config.PermissionsConfig{
		Rules: []config.PermissionRule{
			{Pattern: "bash", Bash: "allow"},
		},
	}, nil)
	if got := eval.Evaluate("bash", "echo hi"); got != Allow {
		t.Errorf("toolName rule: want Allow, got %v", got)
	}
}

// ── Priority chain ────────────────────────────────────────────────────────────

// TestPriorityChain verifies that rules > agent tools > global > default.
func TestPriorityChain_RulesOverrideAll(t *testing.T) {
	eval := New(config.PermissionsConfig{
		Bash: "allow",
		Rules: []config.PermissionRule{
			{Pattern: "sudo *", Bash: "deny"},
		},
	}, map[string]string{"bash": "allow"})

	// sudo command: rule says deny despite global+agent allow.
	if got := eval.Evaluate("bash", "sudo rm -rf /"); got != Deny {
		t.Errorf("rules > all: want Deny for sudo, got %v", got)
	}
	// Normal command: no rule match, falls to global allow.
	if got := eval.Evaluate("bash", "echo hello"); got != Allow {
		t.Errorf("no rule match → global allow: want Allow, got %v", got)
	}
}

func TestPriorityChain_AgentToolsOverrideGlobal(t *testing.T) {
	eval := New(
		config.PermissionsConfig{Bash: "deny"},
		map[string]string{"bash": "allow"},
	)
	// No rule matches → agent tools win over global.
	if got := eval.Evaluate("bash", "echo hi"); got != Allow {
		t.Errorf("agent tools > global: want Allow, got %v", got)
	}
}

func TestPriorityChain_GlobalOverridesDefault(t *testing.T) {
	// bash default is Ask, but global sets it to Allow.
	eval := New(config.PermissionsConfig{Bash: "allow"}, nil)
	if got := eval.Evaluate("bash", "ls"); got != Allow {
		t.Errorf("global > default: want Allow for bash, got %v", got)
	}
}

func TestPriorityChain_DefaultUsedWhenNothingElseMatches(t *testing.T) {
	eval := New(config.PermissionsConfig{}, nil)
	// bash → Ask (default)
	if got := eval.Evaluate("bash", "ls"); got != Ask {
		t.Errorf("default for bash: want Ask, got %v", got)
	}
	// read → Allow (default)
	if got := eval.Evaluate("read", "/etc/hosts"); got != Allow {
		t.Errorf("default for read: want Allow, got %v", got)
	}
}

// ── Edge cases ────────────────────────────────────────────────────────────────

func TestEvaluate_EmptySubject(t *testing.T) {
	eval := New(config.PermissionsConfig{
		Rules: []config.PermissionRule{
			{Pattern: "*.go", Edit: "deny"},
		},
	}, nil)
	// Empty subject should not panic and should fall through to default.
	got := eval.Evaluate("edit", "")
	if got != Ask {
		t.Errorf("empty subject: want Ask (default), got %v", got)
	}
}

func TestEvaluate_NilAgentTools(t *testing.T) {
	eval := New(config.PermissionsConfig{Bash: "allow"}, nil)
	if got := eval.Evaluate("bash", "ls"); got != Allow {
		t.Errorf("nil agentTools: want Allow, got %v", got)
	}
}

func TestEvaluate_EmptyRules(t *testing.T) {
	eval := New(config.PermissionsConfig{}, nil)
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("Evaluate panicked on empty rules: %v", r)
		}
	}()
	_ = eval.Evaluate("bash", "ls")
}
