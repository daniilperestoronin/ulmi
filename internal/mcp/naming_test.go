package mcp_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/mcp"
)

var toolNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

func TestQualifiedToolName_Basic(t *testing.T) {
	got := mcp.QualifiedToolName("filesystem", "read_file")
	want := "mcp__filesystem__read_file"
	if got != want {
		t.Fatalf("QualifiedToolName() = %q, want %q", got, want)
	}
}

func TestQualifiedToolName_SanitizesInvalidChars(t *testing.T) {
	got := mcp.QualifiedToolName("cursor-guide", "get.cursor/rules")
	want := "mcp__cursor-guide__get_cursor_rules"
	if got != want {
		t.Fatalf("QualifiedToolName() = %q, want %q", got, want)
	}
	if !toolNamePattern.MatchString(got) {
		t.Fatalf("name %q does not match provider pattern", got)
	}
}

func TestQualifiedToolName_TruncatesLongNames(t *testing.T) {
	longServer := strings.Repeat("a", 40)
	longTool := strings.Repeat("b", 40)
	got := mcp.QualifiedToolName(longServer, longTool)
	if len(got) != 64 {
		t.Fatalf("len = %d, want 64", len(got))
	}
	if !toolNamePattern.MatchString(got) {
		t.Fatalf("name %q does not match provider pattern", got)
	}
}

func TestQualifiedToolName_EmptyParts(t *testing.T) {
	got := mcp.QualifiedToolName("", "tool")
	if !toolNamePattern.MatchString(got) {
		t.Fatalf("name %q does not match provider pattern", got)
	}
}

func TestSplitQualifiedToolName(t *testing.T) {
	cases := []struct {
		name       string
		qualified  string
		wantServer string
		wantTool   string
		wantOK     bool
	}{
		{
			name:       "valid",
			qualified:  "mcp__github__list_issues",
			wantServer: "github",
			wantTool:   "list_issues",
			wantOK:     true,
		},
		{
			name:       "tool with delimiter",
			qualified:  "mcp__github__foo__bar",
			wantServer: "github",
			wantTool:   "foo__bar",
			wantOK:     true,
		},
		{
			name:      "missing prefix",
			qualified: "github__list_issues",
			wantOK:    false,
		},
		{
			name:      "missing tool",
			qualified: "mcp__github__",
			wantOK:    false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, tool, ok := mcp.SplitQualifiedToolName(tc.qualified)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !tc.wantOK {
				return
			}
			if server != tc.wantServer {
				t.Fatalf("server = %q, want %q", server, tc.wantServer)
			}
			if tool != tc.wantTool {
				t.Fatalf("tool = %q, want %q", tool, tc.wantTool)
			}
		})
	}
}
