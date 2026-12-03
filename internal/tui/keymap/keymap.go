// Package keymap provides a declarative, configurable keybinding system for
// the ulmi TUI.
//
// Keybindings are expressed as action → key-sequence mappings loaded from the
// TUI configuration section (config.TUIConfig).  Every action has a built-in
// default that is used when no override is present in the configuration.
//
// Most actions use the leader-key mechanism: the user presses the leader key
// (default: Ctrl+X) followed by a single letter.  The leader key itself and
// a handful of "direct" bindings (e.g. Ctrl+Y for copy) can also be
// overridden via configuration.
package keymap

import (
	"slices"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

// Action is a named TUI operation that can be bound to one or more keys.
type Action string

// Predefined action constants.
const (
	// ActionHelp opens the keybindings / slash-command help overlay.
	ActionHelp Action = "help"
	// ActionNew starts a new, empty session.
	ActionNew Action = "new_session"
	// ActionModels opens the interactive model picker.
	ActionModels Action = "models"
	// ActionMode opens the interactive mode picker (build/plan/ask + custom).
	ActionMode Action = "mode"
	// ActionDetails toggles the session-statistics details panel.
	ActionDetails Action = "details"
	// ActionQuit exits ulmi.
	ActionQuit Action = "quit"
	// ActionInit runs config init from within the TUI.
	ActionInit Action = "init"
	// ActionCopy copies the last assistant reply to the clipboard.
	ActionCopy Action = "copy_reply"
	// ActionToggleMouse toggles mouse-capture mode.
	ActionToggleMouse Action = "toggle_mouse"
	// ActionLeader activates the leader-key prefix mode.
	ActionLeader Action = "leader"
	// ActionSessions opens the interactive sessions list.
	ActionSessions Action = "sessions"
	// ActionThemes opens the interactive theme picker.
	ActionThemes Action = "themes"
	// ActionTaskPanel toggles the pinned bottom task panel.
	ActionTaskPanel Action = "task_panel"
	// ActionEditor opens $EDITOR for composing long prompts (power-user path; /editor opens the built-in overlay).
	ActionEditor Action = "editor"
	// ActionUndo undoes the last file mutation.
	ActionUndo Action = "undo"
	// ActionRedo re-applies the last undone file mutation.
	ActionRedo Action = "redo"
	// ActionOpenFile opens the topmost visible file card in an external editor.
	ActionOpenFile Action = "open_file"
	// ActionExpandTool expands or collapses the topmost truncated tool card.
	ActionExpandTool Action = "expand_tool"
	// ActionDiff opens the interactive diff viewer.
	ActionDiff Action = "diff"
	// ActionCycleMode cycles session mode build → plan → ask.
	ActionCycleMode Action = "cycle_mode"
	// ActionHistorySearch opens reverse prompt-history search (Ctrl+R).
	ActionHistorySearch Action = "history_search"
)

// defaults maps every action to its built-in key binding.
// Single-character values are the leader-mode sub-keys (pressed after the
// leader key).  Multi-character values like "ctrl+y" are direct bindings that
// are active without a preceding leader press.
var defaults = map[Action][]string{
	ActionHelp:          {"h"},              // Ctrl+X → H
	ActionNew:           {"n"},              // Ctrl+X → N
	ActionModels:        {"m"},              // Ctrl+X → M
	ActionMode:          {"a"},              // Ctrl+X → A
	ActionDetails:       {"d"},              // Ctrl+X → D
	ActionQuit:          {"q"},              // Ctrl+X → Q
	ActionInit:          {"i"},              // Ctrl+X → I
	ActionCopy:          {"ctrl+y"},         // direct binding
	ActionToggleMouse:   {"ctrl+s"},         // direct binding
	ActionLeader:        {"ctrl+x"},         // leader key itself
	ActionSessions:      {"l"},              // Ctrl+X → L
	ActionThemes:        {"t"},              // Ctrl+X → T
	ActionTaskPanel:     {"b", "ctrl+down"}, // Ctrl+X → B or Ctrl+↓
	ActionEditor:        {"e"},              // Ctrl+X → E
	ActionUndo:          {"u"},              // Ctrl+X → U
	ActionRedo:          {"r"},              // Ctrl+X → R
	ActionOpenFile:      {"ctrl+o"},         // direct binding
	ActionExpandTool:    {"v"},              // Ctrl+X → V
	ActionDiff:          {"f"},              // Ctrl+X → F
	ActionCycleMode:     {"shift+tab"},      // direct binding
	ActionHistorySearch: {"ctrl+r"},         // direct binding
}

// Keymap holds the resolved action→key mappings for a session.
type Keymap struct {
	// leader is the normalised leader-key string (e.g. "ctrl+x").
	leader string
	// bindings maps each action to the resolved key list for that action.
	bindings map[Action][]string
}

// Default returns the Keymap using built-in default bindings.
func Default() Keymap {
	km := Keymap{
		leader:   "ctrl+x",
		bindings: make(map[Action][]string, len(defaults)),
	}
	for action, keys := range defaults {
		km.bindings[action] = slices.Clone(keys)
	}
	return km
}

// Load builds a Keymap from the TUI configuration section, falling back to
// built-in defaults for any action that is not explicitly overridden.
//
// The leader key is set from cfg.LeaderKey when non-empty.  Individual action
// keys come from cfg.Keybinds where the map key is the action name string.
// The placeholder "<leader>" in a binding value is replaced with the resolved
// leader key.
func Load(cfg config.TUIConfig) Keymap {
	km := Default()

	if cfg.LeaderKey != "" {
		km.leader = strings.ToLower(cfg.LeaderKey)
		km.bindings[ActionLeader] = []string{km.leader}
	}

	for name, key := range cfg.Keybinds {
		if key == "" {
			continue
		}
		resolved := strings.ReplaceAll(strings.ToLower(key), "<leader>", km.leader)
		km.bindings[Action(name)] = []string{resolved}
	}

	return km
}

// Leader returns the normalised leader-key string (e.g. "ctrl+x").
func (km Keymap) Leader() string { return km.leader }

// Keys returns the bound key list for action.  When the action has no
// explicit binding the built-in default keys are returned.  Returns nil when
// the action is completely unknown.
func (km Keymap) Keys(action Action) []string {
	if keys, ok := km.bindings[action]; ok {
		return keys
	}
	if keys, ok := defaults[action]; ok {
		return slices.Clone(keys)
	}
	return nil
}

// Matches reports whether key matches any bound key for action.
// Comparison is case-insensitive.
func (km Keymap) Matches(action Action, key string) bool {
	k := strings.ToLower(key)
	for _, bound := range km.Keys(action) {
		if strings.ToLower(bound) == k {
			return true
		}
	}
	return false
}

// IsDirectBinding reports whether key is a direct (non-leader) binding.
// Single-rune keys are leader sub-keys; chords (ctrl+y) and named keys
// (escape, enter, tab, …) are direct.
func IsDirectBinding(key string) bool {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" {
		return false
	}
	if strings.Contains(k, "+") {
		return true
	}
	return len([]rune(k)) > 1
}

// MatchesDirect reports whether key matches a direct (non-leader) binding
// for action. Leader sub-keys such as "b" do not match here.
func (km Keymap) MatchesDirect(action Action, key string) bool {
	k := strings.ToLower(key)
	for _, bound := range km.Keys(action) {
		if !IsDirectBinding(bound) {
			continue
		}
		if strings.ToLower(bound) == k {
			return true
		}
	}
	return false
}

// IsLeader reports whether key is the leader key.
func (km Keymap) IsLeader(key string) bool {
	return strings.ToLower(key) == km.leader
}

// Conflicts returns pairs of (action1, action2) that share at least one common
// bound key.  It is informational — the keymap is still fully usable when
// conflicts exist; the first match in action-definition order wins.
func (km Keymap) Conflicts() [][2]Action {
	// Build an inverted index: key → actions.
	inv := make(map[string][]Action)
	for action := range defaults {
		for _, k := range km.Keys(action) {
			k = strings.ToLower(k)
			inv[k] = append(inv[k], action)
		}
	}
	var pairs [][2]Action
	for _, actions := range inv {
		if len(actions) < 2 {
			continue
		}
		pairs = append(pairs, [2]Action{actions[0], actions[1]})
	}
	return pairs
}
