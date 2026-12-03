package slash_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/slash"
)

func registry(t *testing.T) *slash.Registry {
	t.Helper()
	return slash.NewRegistry(nil)
}

// ── Parse ─────────────────────────────────────────────────────────────────────

func TestParse_KnownCommands(t *testing.T) {
	t.Parallel()
	r := registry(t)
	tests := []struct {
		input  string
		action slash.Action
	}{
		{"/help", slash.ActionHelp},
		{"/new", slash.ActionNew},
		{"/clear", slash.ActionNew}, // alias
		{"/model", slash.ActionModel},
		{"/mode", slash.ActionMode},
		{"/agents", slash.ActionAgents},
		{"/attach", slash.ActionAttach},
		{"/export-subtask", slash.ActionExportSubtask},
		{"/details", slash.ActionDetails},
		{"/status", slash.ActionStatus},
		{"/context", slash.ActionContext},
		{"/thinking", slash.ActionThinking},
		{"/tool-output", slash.ActionToolOutput},
		{"/tools-output", slash.ActionToolOutput},
		{"/exit", slash.ActionExit},
		{"/quit", slash.ActionExit}, // alias
		{"/q", slash.ActionExit},    // alias
		{"/init", slash.ActionInit},
		{"/mcp", slash.ActionMCP},
		{"/skills", slash.ActionSkills},
		{"/plan", slash.ActionPlan},
		{"/ask", slash.ActionAsk},
		{"/build", slash.ActionBuild},
		{"/permissions", slash.ActionPermissions},
		{"/perms", slash.ActionPermissions},
		{"/fork", slash.ActionFork},
		{"/goal", slash.ActionGoal},
		{"/usage", slash.ActionUsage},
		{"/cost", slash.ActionUsage},
		{"/copy", slash.ActionCopy},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()
			cmd, ok := r.Parse(tt.input)
			if !ok {
				t.Fatalf("Parse(%q) returned false", tt.input)
			}
			if cmd.Action != tt.action {
				t.Errorf("action = %q; want %q", cmd.Action, tt.action)
			}
		})
	}
}

func TestParse_WithoutLeadingSlash(t *testing.T) {
	t.Parallel()
	cmd, ok := registry(t).Parse("help")
	if !ok {
		t.Fatal("Parse should work without a leading /")
	}
	if cmd.Action != slash.ActionHelp {
		t.Errorf("action = %q; want %q", cmd.Action, slash.ActionHelp)
	}
}

func TestParse_CaseInsensitive(t *testing.T) {
	t.Parallel()
	r := registry(t)
	cases := []string{"/HELP", "/Help", "/hElP"}
	for _, s := range cases {
		t.Run(s, func(t *testing.T) {
			t.Parallel()
			cmd, ok := r.Parse(s)
			if !ok {
				t.Fatalf("Parse(%q) returned false", s)
			}
			if cmd.Action != slash.ActionHelp {
				t.Errorf("action = %q; want help", cmd.Action)
			}
		})
	}
}

func TestParse_UnknownCommand(t *testing.T) {
	t.Parallel()
	_, ok := registry(t).Parse("/unknown_cmd_xyz")
	if ok {
		t.Error("Parse of unknown command should return false")
	}
}

func TestParse_EmptyString(t *testing.T) {
	t.Parallel()
	_, ok := registry(t).Parse("")
	if ok {
		t.Error("Parse of empty string should return false")
	}
}

func TestParse_SlashOnly(t *testing.T) {
	t.Parallel()
	_, ok := registry(t).Parse("/")
	if ok {
		t.Error("Parse of bare / should return false")
	}
}

// ── Autocomplete ──────────────────────────────────────────────────────────────

func TestAutocomplete_PrefixH(t *testing.T) {
	t.Parallel()
	matches := registry(t).Autocomplete("/h")
	if len(matches) == 0 {
		t.Fatal("expected at least one match for /h")
	}
	found := false
	for _, m := range matches {
		if m.Action == slash.ActionHelp {
			found = true
		}
	}
	if !found {
		t.Error("/help should appear in autocomplete results for /h")
	}
}

func TestAutocomplete_PrefixQ(t *testing.T) {
	t.Parallel()
	matches := registry(t).Autocomplete("/q")
	if len(matches) == 0 {
		t.Fatal("expected matches for /q")
	}
	found := false
	for _, m := range matches {
		if m.Action == slash.ActionExit {
			found = true
		}
	}
	if !found {
		t.Error("/exit should appear in autocomplete via /q alias prefix")
	}
}

func TestAutocomplete_BareSlash(t *testing.T) {
	t.Parallel()
	r := registry(t)
	builtinCount := 0
	for _, cmd := range r.All() {
		if !cmd.Custom {
			builtinCount++
		}
	}
	matches := r.Autocomplete("/")
	if len(matches) != builtinCount {
		t.Errorf("bare / should return all %d built-in commands, got %d", builtinCount, len(matches))
	}
}

func TestAutocomplete_EmptyPrefix(t *testing.T) {
	t.Parallel()
	matches := registry(t).Autocomplete("")
	if matches == nil || len(matches) != 0 {
		t.Errorf("expected empty slice for empty prefix, got %#v", matches)
	}
}

func TestAutocomplete_NoMatches(t *testing.T) {
	t.Parallel()
	matches := registry(t).Autocomplete("/zzzzz")
	if matches == nil || len(matches) != 0 {
		t.Errorf("expected empty slice for non-matching prefix, got %#v", matches)
	}
}

func TestAutocomplete_WithoutSlash(t *testing.T) {
	t.Parallel()
	matches := registry(t).Autocomplete("mo")
	found := false
	for _, m := range matches {
		if m.Action == slash.ActionModel {
			found = true
		}
	}
	if !found {
		t.Error("expected /model in autocomplete for prefix 'mo'")
	}
}

func TestAutocomplete_PrefixSk(t *testing.T) {
	t.Parallel()
	matches := registry(t).Autocomplete("/sk")
	found := false
	for _, m := range matches {
		if m.Action == slash.ActionSkills {
			found = true
		}
	}
	if !found {
		t.Error("expected /skills in autocomplete for prefix /sk")
	}
}

// ── IsSlash ───────────────────────────────────────────────────────────────────

func TestIsSlash_True(t *testing.T) {
	t.Parallel()
	if !slash.IsSlash("/help") {
		t.Error("expected true for /help")
	}
}

func TestIsSlash_False(t *testing.T) {
	t.Parallel()
	if slash.IsSlash("hello world") {
		t.Error("expected false for plain text")
	}
}

// ── All ───────────────────────────────────────────────────────────────────────

func TestAll_NonEmpty(t *testing.T) {
	t.Parallel()
	cmds := registry(t).All()
	if len(cmds) == 0 {
		t.Error("All() must return a non-empty list")
	}
}

func TestAll_ReturnsCopy(t *testing.T) {
	t.Parallel()
	r := registry(t)
	a := r.All()
	b := r.All()
	a[0].Name = "mutated"
	if b[0].Name == "mutated" {
		t.Error("All() must return an independent copy")
	}
}

func TestRegistry_ParseAllFilter_WithoutGlobal(t *testing.T) {
	t.Parallel()
	r := slash.NewRegistry(nil)
	cmd, ok := r.Parse("/help")
	if !ok || cmd.Action != slash.ActionHelp {
		t.Fatalf("Parse help = %+v %v", cmd, ok)
	}
	cmd, args, ok := r.ParseWithArgs("/model ollama/qwen3")
	if !ok || cmd.Action != slash.ActionModel || args != "ollama/qwen3" {
		t.Fatalf("ParseWithArgs = %+v %q %v", cmd, args, ok)
	}
	if _, ok := r.Custom("nope"); ok {
		t.Fatal("empty registry must not have custom commands")
	}
	all := r.All()
	if len(all) == 0 {
		t.Fatal("All must include builtins")
	}
	filtered := r.Filter("/h")
	auto := r.Autocomplete("/h")
	if len(filtered) == 0 || len(filtered) != len(auto) {
		t.Fatalf("Filter = %d Autocomplete = %d", len(filtered), len(auto))
	}
}
