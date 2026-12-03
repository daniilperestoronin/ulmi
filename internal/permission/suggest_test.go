package permission_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/permission"
)

func TestSuggestAllowPattern_Bash(t *testing.T) {
	cases := []struct {
		cmd       string
		pattern   string
		persistOK bool
	}{
		{"sleep 15", "sleep *", true},
		{"git status", "git status *", true},
		{"git status --porcelain", "git status *", true},
		{"go test ./...", "go test *", true},
		{"npm install lodash", "npm install *", true},
		{"rm -rf ./tmp", "rm *", false},
		{"sudo apt update", "sudo *", false},
		{"curl https://x", "curl *", false},
		{"echo hi && rm -rf /", "", false},
		{"", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.cmd, func(t *testing.T) {
			got := permission.SuggestAllowPattern("bash", tc.cmd)
			if got.Pattern != tc.pattern {
				t.Errorf("pattern = %q, want %q", got.Pattern, tc.pattern)
			}
			if got.PersistOK != tc.persistOK {
				t.Errorf("PersistOK = %v, want %v", got.PersistOK, tc.persistOK)
			}
		})
	}
}

func TestSuggestAllowPattern_EditPath(t *testing.T) {
	got := permission.SuggestAllowPattern("edit", "internal/tui/app.go")
	if got.Pattern != "**/*.go" {
		t.Errorf("pattern = %q, want **/*.go", got.Pattern)
	}
	if !got.PersistOK {
		t.Error("expected PersistOK")
	}
}

func TestSuggestAllowPattern_UnknownTool(t *testing.T) {
	got := permission.SuggestAllowPattern("task", "explore")
	if got.Pattern != "" {
		t.Errorf("expected empty pattern, got %q", got.Pattern)
	}
}

func TestSuggestAllowPattern_Webfetch(t *testing.T) {
	got := permission.SuggestAllowPattern("webfetch", "https://docs.example.com/page")
	if got.Pattern != "*://docs.example.com/*" {
		t.Errorf("pattern = %q, want *://docs.example.com/*", got.Pattern)
	}
	if !got.PersistOK {
		t.Error("expected PersistOK")
	}
}

func TestSuggestAllowPattern_Websearch(t *testing.T) {
	got := permission.SuggestAllowPattern("websearch", "golang context")
	if got.Pattern != "*" {
		t.Errorf("pattern = %q, want *", got.Pattern)
	}
}

func TestNewAllowRule(t *testing.T) {
	bash := permission.NewAllowRule("bash", "sleep *")
	if bash.Pattern != "sleep *" || bash.Bash != "allow" {
		t.Errorf("bash rule = %+v", bash)
	}
	edit := permission.NewAllowRule("edit", "**/*.go")
	if edit.Edit != "allow" {
		t.Errorf("edit rule = %+v", edit)
	}
	read := permission.NewAllowRule("read", "*.env")
	if read.Tools["read"] != "allow" {
		t.Errorf("read rule = %+v", read)
	}
}
