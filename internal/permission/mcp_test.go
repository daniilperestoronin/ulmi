package permission_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/permission"
)

func TestEvaluate_MCPServerPermissions(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{}, nil)
	eval.SetMCP(map[string]config.MCPServerConfig{
		"github": {
			Permissions: map[string]string{
				"create_issue": "ask",
				"list_issues":  "allow",
			},
		},
	})

	if got := eval.Evaluate("mcp__github__create_issue", ""); got != permission.Ask {
		t.Errorf("create_issue: want Ask, got %v", got)
	}
	if got := eval.Evaluate("mcp__github__list_issues", ""); got != permission.Allow {
		t.Errorf("list_issues: want Allow, got %v", got)
	}
	// Unknown tool from server with no "*" → hardcoded default Allow.
	if got := eval.Evaluate("mcp__github__other", ""); got != permission.Allow {
		t.Errorf("other: want Allow, got %v", got)
	}
}

func TestEvaluate_MCPServerWildcard(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{}, nil)
	eval.SetMCP(map[string]config.MCPServerConfig{
		"github": {
			Permissions: map[string]string{
				"*":           "ask",
				"list_issues": "allow",
			},
		},
	})

	if got := eval.Evaluate("mcp__github__create_issue", ""); got != permission.Ask {
		t.Errorf("create_issue via *: want Ask, got %v", got)
	}
	if got := eval.Evaluate("mcp__github__list_issues", ""); got != permission.Allow {
		t.Errorf("list_issues explicit: want Allow, got %v", got)
	}
}

func TestEvaluate_PermissionsTools_OverridesMCP(t *testing.T) {
	eval := permission.New(config.PermissionsConfig{
		Tools: map[string]string{
			"mcp__github__create_issue": "deny",
		},
	}, nil)
	eval.SetMCP(map[string]config.MCPServerConfig{
		"github": {
			Permissions: map[string]string{
				"create_issue": "allow",
			},
		},
	})
	if got := eval.Evaluate("mcp__github__create_issue", ""); got != permission.Deny {
		t.Errorf("permissions.tools should win over mcp.permissions: got %v", got)
	}
}
