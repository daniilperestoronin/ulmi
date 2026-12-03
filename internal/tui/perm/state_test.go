package perm_test

import (
	"slices"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/read"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/write"
	"github.com/daniilperestoronin/ulmi/internal/tui/perm"
	"github.com/daniilperestoronin/ulmi/internal/tui/turn"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

func TestState_RebuildEval_UsesOwnModeNotApp(t *testing.T) {
	t.Parallel()

	p := perm.New()
	p.Mode = permission.ModePlan
	p.Preset = permission.PresetDontAsk
	p.RebuildEval(config.PermissionsConfig{}, nil)
	if p.Eval == nil {
		t.Fatal("RebuildEval must set Eval")
	}
	if p.Eval.Mode() != permission.ModePlan {
		t.Fatalf("eval mode = %q, want plan", p.Eval.Mode())
	}
	if p.Eval.Preset() != permission.PresetDontAsk {
		t.Fatalf("eval preset = %q, want dont_ask", p.Eval.Preset())
	}
}

func TestState_CycleMode_BuildPlanAsk(t *testing.T) {
	t.Parallel()

	p := perm.New()
	if got := p.CycleMode(); got != permission.ModePlan {
		t.Fatalf("first cycle = %q, want plan", got)
	}
	if got := p.CycleMode(); got != permission.ModeAsk {
		t.Fatalf("second cycle = %q, want ask", got)
	}
	if got := p.CycleMode(); got != permission.ModeBuild {
		t.Fatalf("third cycle = %q, want build", got)
	}
}

func TestState_ToolsForMode_ReadonlyIntersect(t *testing.T) {
	t.Parallel()

	all := tool.NewRegistry()
	all.Register(read.New())
	all.Register(write.New())
	def := agent.Def{Name: "build"}

	p := perm.New()
	p.SetMode(permission.ModeBuild)
	if !toolRegistered(p.ToolsForMode(def, all), "write") {
		t.Fatal("build mode must keep write")
	}

	p.SetMode(permission.ModePlan)
	got := p.ToolsForMode(def, all)
	if toolRegistered(got, "write") {
		t.Fatal("plan mode must drop write")
	}
	if !toolRegistered(got, "read") {
		t.Fatal("plan mode must keep read")
	}
}

func TestBuiltinSessionMode_KnownProfiles(t *testing.T) {
	t.Parallel()
	if mode, ok := perm.BuiltinSessionMode("plan"); !ok || mode != permission.ModePlan {
		t.Fatalf("plan = %q ok=%v", mode, ok)
	}
	if _, ok := perm.BuiltinSessionMode("custom"); ok {
		t.Fatal("custom must not map to a session mode")
	}
}

func TestState_Configure_DefaultMode(t *testing.T) {
	t.Parallel()
	p := perm.New()
	p.Mode = ""
	p.Configure(config.PermissionsConfig{DefaultMode: "plan", Preset: "accept_edits"}, map[string]string{"read": "allow"})
	if p.Mode != permission.ModePlan {
		t.Fatalf("mode = %q", p.Mode)
	}
	if p.Preset != permission.PresetAcceptEdits {
		t.Fatalf("preset = %q", p.Preset)
	}
	if p.AgentTools["read"] != "allow" {
		t.Fatalf("tools = %+v", p.AgentTools)
	}
}

func TestMCPConfigs_Nil(t *testing.T) {
	t.Parallel()
	if perm.MCPConfigs(nil) != nil {
		t.Fatal("nil manager must return nil configs")
	}
}

func TestState_SessionGrants_NilAndShared(t *testing.T) {
	t.Parallel()
	var p *perm.State
	if p.SessionGrants() != nil {
		t.Fatal("nil State must return nil grants")
	}
	p = perm.New()
	g := p.SessionGrants()
	if g == nil {
		t.Fatal("New must allocate grants")
	}
	g.Add("bash", "echo hi")
	if !p.SessionGrants().Allows("bash", "echo hi") {
		t.Fatal("grants store must be shared on the bucket")
	}
}

func TestState_ApplyDecision_SessionGrant(t *testing.T) {
	t.Parallel()

	p := perm.New()
	p.RebuildEval(config.PermissionsConfig{}, nil)
	out := p.ApplyDecision(perm.DecisionInput{
		Decision: strip.ConfirmSession,
		ToolName: "bash",
		Subject:  "ls",
		Pattern:  "ls",
	})
	if len(out.Notices) != 0 {
		t.Fatalf("session grant must not persist: %+v", out.Notices)
	}
	if !p.Grants.Allows("bash", "ls") {
		t.Fatal("session grant must allow bash/ls")
	}
}

func TestState_ApproveCurrent_StartsExecuteWhenQueueDone(t *testing.T) {
	t.Parallel()

	p := perm.New()
	p.Pending = &perm.Pending{
		ToAsk: []turn.AskItem{{Call: llm.ToolCall{ID: "1", Name: "bash"}, Subject: "ls"}},
	}
	out := p.ApproveCurrent()
	if !out.StartExecute || !out.CloseConfirm {
		t.Fatalf("queue drain must close confirm and start execute: %+v", out)
	}
	if len(out.Approved) != 1 || out.Approved[0].ID != "1" {
		t.Fatalf("approved = %+v", out.Approved)
	}
	if p.Pending != nil {
		t.Fatal("pending must be cleared")
	}
}

func TestState_DenyCurrent_RecordsErrorResult(t *testing.T) {
	t.Parallel()

	p := perm.New()
	p.Pending = &perm.Pending{
		ToAsk: []turn.AskItem{{Call: llm.ToolCall{ID: "1", Name: "bash"}, Subject: "ls"}},
	}
	out := p.DenyCurrent()
	if !out.StartExecute {
		t.Fatal("deny of last item must start execute with deny result")
	}
	if len(out.Results) != 1 || !out.Results[0].IsError {
		t.Fatalf("results = %+v", out.Results)
	}
}

func TestOverlayToolNames_BuiltinThenExtras(t *testing.T) {
	t.Parallel()
	got := perm.OverlayToolNames(config.PermissionsConfig{
		Tools: map[string]string{"custom": "ask", "mcp__x": "allow", "read": "allow"},
	})
	if got[0] != "read" {
		t.Fatalf("builtins first, got %q", got[0])
	}
	if !slices.Contains(got, "custom") {
		t.Fatalf("missing extra tool: %v", got)
	}
	if slices.Contains(got, "mcp__x") {
		t.Fatalf("mcp tools must stay out of the overlay: %v", got)
	}
}

func TestFillPermissionToolLevels_EngineDefaults(t *testing.T) {
	t.Parallel()
	got := perm.FillToolLevels(config.PermissionsConfig{}, []string{"read", "bash"})
	if got.Tools["read"] != permission.EffectiveToolLevel(config.PermissionsConfig{}, "read") {
		t.Fatalf("read = %q", got.Tools["read"])
	}
	if got.Tools["bash"] != "ask" {
		t.Fatalf("bash = %q", got.Tools["bash"])
	}
	filled := perm.FillToolLevels(config.PermissionsConfig{
		Tools: map[string]string{"read": "deny"},
	}, []string{"read"})
	if filled.Tools["read"] != "deny" {
		t.Fatalf("explicit level must be kept, got %q", filled.Tools["read"])
	}
}

func toolRegistered(reg *tool.Registry, name string) bool {
	if reg == nil {
		return false
	}
	_, ok := reg.Get(name)
	return ok
}
