package permission

import "testing"

func TestSplitQualifiedToolName_ParsesMCPConvention(t *testing.T) {
	t.Parallel()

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
		{
			name:      "empty server",
			qualified: "mcp____tool",
			wantOK:    false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server, tool, ok := splitQualifiedToolName(tc.qualified)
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
