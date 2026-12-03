package permission_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/permission"
)

func TestSessionGrants_AllowsPrefix(t *testing.T) {
	g := permission.NewSessionGrants()
	g.Add("bash", "sleep *")
	if !g.Allows("bash", "sleep 15") {
		t.Fatal("expected sleep 15 allowed")
	}
	if !g.Allows("bash", "sleep 10") {
		t.Fatal("expected sleep 10 allowed")
	}
	if g.Allows("bash", "echo hi") {
		t.Fatal("echo should not match sleep *")
	}
}

func TestSessionGrants_Dedup(t *testing.T) {
	g := permission.NewSessionGrants()
	g.Add("bash", "sleep *")
	g.Add("bash", "sleep *")
	g.Add("bash", "")
	if !g.Allows("bash", "sleep 1") {
		t.Fatal("expected allow after dedup add")
	}
}

func TestEvaluator_SessionGrantsBeforeAsk(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{Bash: "ask"}, nil)
	g := permission.NewSessionGrants()
	g.Add("bash", "sleep *")
	eval.SetSessionGrants(g)
	if got := eval.Evaluate("bash", "sleep 15"); got != permission.Allow {
		t.Fatalf("got %v, want Allow", got)
	}
}

func TestEvaluator_HardGateBeatsSessionGrants(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{Bash: "ask"}, nil)
	eval.SetMode(permission.ModePlan)
	g := permission.NewSessionGrants()
	g.Add("bash", "sleep *")
	eval.SetSessionGrants(g)
	if got := eval.Evaluate("bash", "sleep 15"); got != permission.Deny {
		t.Fatalf("got %v, want Deny", got)
	}
}

func TestEvaluator_DenyRuleBeatsSessionGrants(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{
		Bash: "ask",
		Rules: []config.PermissionRule{
			{Pattern: "rm *", Bash: "deny"},
		},
	}, nil)
	g := permission.NewSessionGrants()
	g.Add("bash", "rm *")
	eval.SetSessionGrants(g)
	if got := eval.Evaluate("bash", "rm -rf ./x"); got != permission.Deny {
		t.Fatalf("deny rule must beat session grant, got %v", got)
	}
}
