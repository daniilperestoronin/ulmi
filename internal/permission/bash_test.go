package permission_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/permission"
)

func TestEvaluator_BashAllowPatterns_RequireSimpleCommands(t *testing.T) {
	t.Parallel()
	cases := []struct {
		command string
		want    permission.Level
	}{
		{"git status --porcelain", permission.Allow},
		{"git status -- 'ordinary file.txt'", permission.Allow},
		{"git status --porcelain; printf audit", permission.Ask},
		{"git status --porcelain && printf audit", permission.Ask},
		{"git status --porcelain || printf audit", permission.Ask},
		{"git status --porcelain | cat", permission.Ask},
		{"git status --porcelain &", permission.Ask},
		{"git status > output", permission.Ask},
		{"git status < input", permission.Ask},
		{"git status $(printf audit)", permission.Ask},
		{"git status `printf audit`", permission.Ask},
		{"git status \"$(printf audit)\"", permission.Ask},
		{"git status ${VALUE}", permission.Ask},
		{"git status --porcelain\nprintf audit", permission.Ask},
		{"git status \\\nprintf audit", permission.Ask},
		{"git status 'unterminated", permission.Ask},
		{"git status -- 'semi;colon'", permission.Ask},
		{"git status # comment", permission.Ask},
		{"other/git status --porcelain", permission.Ask},
	}
	for _, tc := range cases {
		t.Run(tc.command, func(t *testing.T) {
			t.Parallel()
			for _, persisted := range []bool{false, true} {
				eval := bashPatternEvaluator(t, "git status *", persisted)
				if got := eval.Evaluate("bash", tc.command); got != tc.want {
					t.Errorf("persisted=%v: got %s, want %s", persisted, got, tc.want)
				}
			}
		})
	}
}

func TestEvaluator_BashAllowPatterns_RespectArgumentBoundaries(t *testing.T) {
	t.Parallel()
	for _, persisted := range []bool{false, true} {
		eval := bashPatternEvaluator(t, "git status", persisted)
		for _, command := range []string{"git status", "git status --short", "git status\t--short"} {
			if got := eval.Evaluate("bash", command); got != permission.Allow {
				t.Errorf("persisted=%v command=%q: got %s, want allow", persisted, command, got)
			}
		}
		if got := eval.Evaluate("bash", "git status-other"); got != permission.Ask {
			t.Errorf("persisted=%v: got %s for different subcommand, want ask", persisted, got)
		}
	}
}

func TestEvaluator_BashAllowPatterns_KeepExplicitPolicy(t *testing.T) {
	t.Parallel()
	const command = "git status --short; printf audit"
	cases := []struct {
		name string
		cfg  config.PermissionsConfig
		want permission.Level
	}{
		{"unrestricted global", config.PermissionsConfig{Bash: "allow"}, permission.Allow},
		{"deny rule", config.PermissionsConfig{Rules: []config.PermissionRule{{Pattern: "git status *", Bash: "deny"}}}, permission.Deny},
		{"tool name rule", config.PermissionsConfig{Rules: []config.PermissionRule{{Pattern: "bash", Bash: "allow"}}}, permission.Ask},
		{"dont ask", config.PermissionsConfig{Preset: "dont_ask", Rules: []config.PermissionRule{{Pattern: "*", Bash: "allow"}}}, permission.Deny},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := permission.New(tc.cfg, nil).Evaluate("bash", command); got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}
		})
	}
}

func TestSuggestAllowPattern_Bash_RejectsComplexCommands(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		"git status; printf audit", "git status $(printf audit)",
		"git status `printf audit`", "git status > output", "git status\nprintf audit",
		"git status 'unterminated", "git '*'", "g?t status",
		"git 'status --short'", "'two words' argument",
		"git '' reset --hard", "git \"\" push --force",
		"'' git reset --hard", "\"\" git push --force",
	} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			if got := permission.SuggestAllowPattern("bash", command); got.Pattern != "" || got.PersistOK {
				t.Errorf("unsafe suggestion: %+v", got)
			}
		})
	}
}

func TestSuggestAllowPattern_Bash_PreservesUnicodeWhitespace(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		"git\u00a0reset --hard", "\u2003git reset --hard",
		"git reset\u00a0 --hard", "git reset\u00a0",
	} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			suggestion := permission.SuggestAllowPattern("bash", command)
			if suggestion.Pattern == "" {
				return
			}
			for _, persisted := range []bool{false, true} {
				eval := bashPatternEvaluator(t, suggestion.Pattern, persisted)
				if got := eval.Evaluate("bash", "git reset --hard"); got != permission.Ask {
					t.Errorf("persisted=%v: %q grants a different command: %s", persisted, suggestion.Pattern, got)
				}
			}
		})
	}
}

func bashPatternEvaluator(t *testing.T, pattern string, persisted bool) *permission.Evaluator {
	t.Helper()
	if persisted {
		return permission.New(config.PermissionsConfig{
			Rules: []config.PermissionRule{permission.NewAllowRule("bash", pattern)},
		}, nil)
	}
	eval := permission.New(config.PermissionsConfig{}, nil)
	grants := permission.NewSessionGrants()
	grants.Add("bash", pattern)
	eval.SetSessionGrants(grants)
	return eval
}
