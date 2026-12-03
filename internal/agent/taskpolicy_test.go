package agent

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

func TestMatchTaskPattern(t *testing.T) {
	cases := []struct {
		pattern string
		name    string
		want    bool
	}{
		{"explore", "explore", true},
		{"explore", "implementer", false},
		{"impl*", "implementer", true},
		{"impl*", "explore", false},
		{"*", "anything", true},
		{"", "explore", false},
	}
	for _, tc := range cases {
		t.Run(tc.pattern+"_"+tc.name, func(t *testing.T) {
			if got := matchTaskPattern(tc.pattern, tc.name); got != tc.want {
				t.Errorf("matchTaskPattern(%q, %q) = %v, want %v", tc.pattern, tc.name, got, tc.want)
			}
		})
	}
}

func TestTaskPolicy_FirstMatchWins(t *testing.T) {
	p := NewTaskPolicy(config.TaskPermissionsConfig{
		Rules: []config.TaskPermissionRule{
			{Pattern: "impl*", Allow: true},
			{Pattern: "*", Allow: false},
		},
	})
	if !p.Allow("implementer") {
		t.Fatal("implementer should match impl* first")
	}
	if p.Allow("explore") {
		t.Fatal("explore should be denied by *")
	}
}
