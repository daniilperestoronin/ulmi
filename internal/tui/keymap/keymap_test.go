package keymap_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/tui/keymap"
)

// ── Default ───────────────────────────────────────────────────────────────────

func TestDefault_Leader(t *testing.T) {
	km := keymap.Default()
	if km.Leader() != "ctrl+x" {
		t.Errorf("leader = %q; want ctrl+x", km.Leader())
	}
}

func TestDefault_AllActionsHaveKeys(t *testing.T) {
	km := keymap.Default()
	actions := []keymap.Action{
		keymap.ActionHelp,
		keymap.ActionNew,
		keymap.ActionModels,
		keymap.ActionMode,
		keymap.ActionDetails,
		keymap.ActionExpandTool,
		keymap.ActionQuit,
		keymap.ActionInit,
		keymap.ActionCopy,
		keymap.ActionToggleMouse,
		keymap.ActionLeader,
		keymap.ActionCycleMode,
	}
	for _, a := range actions {
		if len(km.Keys(a)) == 0 {
			t.Errorf("action %q has no default keys", a)
		}
	}
}

func TestDefault_IsLeader(t *testing.T) {
	km := keymap.Default()
	if !km.IsLeader("ctrl+x") {
		t.Error("ctrl+x should be the leader key")
	}
	if km.IsLeader("ctrl+y") {
		t.Error("ctrl+y should not be the leader key")
	}
}

// ── Matches ───────────────────────────────────────────────────────────────────

func TestMatches_Help(t *testing.T) {
	km := keymap.Default()
	if !km.Matches(keymap.ActionHelp, "h") {
		t.Error("h should match ActionHelp")
	}
	if km.Matches(keymap.ActionHelp, "x") {
		t.Error("x should not match ActionHelp")
	}
}

func TestMatches_CaseInsensitive(t *testing.T) {
	km := keymap.Default()
	if !km.Matches(keymap.ActionHelp, "H") {
		t.Error("H (uppercase) should match ActionHelp case-insensitively")
	}
}

func TestMatches_DirectBinding(t *testing.T) {
	km := keymap.Default()
	if !km.Matches(keymap.ActionCopy, "ctrl+y") {
		t.Error("ctrl+y should match ActionCopy")
	}
}

func TestIsDirectBinding(t *testing.T) {
	t.Parallel()
	tests := []struct {
		key  string
		want bool
	}{
		{"b", false},
		{"h", false},
		{"ctrl+down", true},
		{"ctrl+y", true},
		{"shift+tab", true},
		{"escape", true},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			t.Parallel()
			if got := keymap.IsDirectBinding(tt.key); got != tt.want {
				t.Errorf("IsDirectBinding(%q) = %v; want %v", tt.key, got, tt.want)
			}
		})
	}
}

func TestMatchesDirect_TaskPanel(t *testing.T) {
	km := keymap.Default()
	if !km.Matches(keymap.ActionTaskPanel, "b") {
		t.Error("b should match ActionTaskPanel via Matches (leader sub-key)")
	}
	if km.MatchesDirect(keymap.ActionTaskPanel, "b") {
		t.Error("b must not match ActionTaskPanel via MatchesDirect")
	}
	if !km.MatchesDirect(keymap.ActionTaskPanel, "ctrl+down") {
		t.Error("ctrl+down should match ActionTaskPanel via MatchesDirect")
	}
}

// ── Load ──────────────────────────────────────────────────────────────────────

func TestLoad_DefaultsForEmptyConfig(t *testing.T) {
	km := keymap.Load(config.TUIConfig{})
	if km.Leader() != "ctrl+x" {
		t.Errorf("leader = %q; want ctrl+x", km.Leader())
	}
	if !km.Matches(keymap.ActionModels, "m") {
		t.Error("m should match ActionModels by default")
	}
}

func TestLoad_OverridesLeaderKey(t *testing.T) {
	km := keymap.Load(config.TUIConfig{LeaderKey: "ctrl+b"})
	if km.Leader() != "ctrl+b" {
		t.Errorf("leader = %q; want ctrl+b", km.Leader())
	}
	if !km.IsLeader("ctrl+b") {
		t.Error("IsLeader should return true for the overridden leader ctrl+b")
	}
}

func TestLoad_OverridesSpecificBinding(t *testing.T) {
	km := keymap.Load(config.TUIConfig{
		Keybinds: map[string]string{"models": "p"},
	})
	if !km.Matches(keymap.ActionModels, "p") {
		t.Error("p should match ActionModels after override")
	}
	if km.Matches(keymap.ActionModels, "m") {
		t.Error("original binding m should be replaced by override")
	}
}

func TestLoad_FallbackForUnknownAction(t *testing.T) {
	km := keymap.Load(config.TUIConfig{})
	// An action not present in cfg still gets its default.
	if !km.Matches(keymap.ActionMode, "a") {
		t.Error("a should match ActionMode via fallback defaults")
	}
}

func TestLoad_ConflictAllowed(t *testing.T) {
	// Two actions mapped to the same key — both should match (caller decides).
	km := keymap.Load(config.TUIConfig{
		Keybinds: map[string]string{
			"models": "z",
			"mode":   "z",
		},
	})
	if !km.Matches(keymap.ActionModels, "z") {
		t.Error("z should match ActionModels")
	}
	if !km.Matches(keymap.ActionMode, "z") {
		t.Error("z should match ActionMode")
	}
}

func TestLoad_LeaderPlaceholderReplaced(t *testing.T) {
	km := keymap.Load(config.TUIConfig{
		LeaderKey: "ctrl+b",
		Keybinds:  map[string]string{"new_session": "<leader>+n"},
	})
	// The placeholder should be resolved to the actual leader key.
	if km.Matches(keymap.ActionNew, "<leader>+n") {
		t.Error("<leader> placeholder should have been expanded")
	}
}

// ── Conflicts ─────────────────────────────────────────────────────────────────

func TestConflicts_DefaultHasNone(t *testing.T) {
	km := keymap.Default()
	conflicts := km.Conflicts()
	if len(conflicts) != 0 {
		t.Errorf("default keymap has %d conflicts; want 0: %v", len(conflicts), conflicts)
	}
}
