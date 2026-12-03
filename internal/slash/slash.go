// Package slash registers and dispatches TUI slash commands.
//
// Parse, ParseWithArgs, All, Filter, Custom, and Autocomplete live on
// *Registry. App holds a per-instance registry; IsSlash is a pure helper.
package slash

import (
	"slices"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/customcmd"
)

// Action identifies a TUI operation triggered by a slash command.
type Action string

// Defined actions — one constant per supported operation.
const (
	// ActionHelp opens the keybindings / command help overlay.
	ActionHelp Action = "help"
	// ActionNew starts a new, empty session while preserving the system prompt.
	ActionNew Action = "new"
	// ActionMode opens the interactive mode picker (build/plan/ask + custom).
	ActionMode Action = "mode"
	// ActionAgents opens the cross-session sub-agent dispatcher.
	ActionAgents Action = "agents"
	// ActionAttach opens a sub-agent job by short or full ID.
	ActionAttach Action = "attach"
	// ActionExportSubtask exports a sub-agent transcript by ID.
	ActionExportSubtask Action = "export-subtask"
	// ActionDetails toggles the session-statistics details panel.
	ActionDetails Action = "details"
	// ActionStatus opens the extended session status panel.
	ActionStatus Action = "status"
	// ActionContext opens the context-window usage breakdown.
	ActionContext Action = "context"
	// ActionModel opens the model picker, or switches inline when given an id.
	ActionModel Action = "model"
	// ActionThinking toggles the display of reasoning/thinking blocks.
	ActionThinking Action = "thinking"
	// ActionToolOutput toggles compact vs full tool-result rendering.
	ActionToolOutput Action = "tool-output"
	// ActionExit exits ulmi, prompting for confirmation if a generation is
	// currently in progress.
	ActionExit Action = "exit"
	// ActionInit runs `config init` inside the TUI to create a starter config.
	ActionInit Action = "init"
	// ActionSessions opens the interactive sessions list.
	ActionSessions Action = "sessions"
	// ActionCompact summarises the conversation to reduce token usage.
	ActionCompact Action = "compact"
	// ActionExport exports the current session to a file.
	ActionExport Action = "export"
	// ActionThemes opens the interactive theme picker.
	ActionThemes Action = "themes"
	// ActionEditor opens the built-in full-screen editor overlay for composing a long prompt.
	ActionEditor Action = "editor"
	// ActionUndo undoes the last file mutation recorded by the snapshot manager.
	ActionUndo Action = "undo"
	// ActionRedo re-applies the last undone file mutation.
	ActionRedo Action = "redo"
	// ActionMCP opens the MCP servers management panel.
	ActionMCP Action = "mcp"
	// ActionDiff opens the interactive diff viewer.
	ActionDiff Action = "diff"
	// ActionSkills opens the skills browser for manual invocation.
	ActionSkills Action = "skills"
	// ActionTasks opens the sub-agent tasks dashboard.
	ActionTasks Action = "tasks"
	// ActionPs opens the shell sessions dashboard (bash / !).
	ActionPs Action = "ps"
	// ActionBatch fans out parallel sub-agent jobs.
	ActionBatch Action = "batch"
	// ActionPlan switches to read-only plan mode (optional prompt).
	ActionPlan Action = "plan"
	// ActionAsk switches to read-only ask mode (optional prompt).
	ActionAsk Action = "ask"
	// ActionBuild switches back to full agent (build) mode.
	ActionBuild Action = "build"
	// ActionPermissions opens the interactive permissions editor.
	ActionPermissions Action = "permissions"
	// ActionFork clones the current session into a new parallel branch.
	ActionFork Action = "fork"
	// ActionGoal sets, shows, or clears the sticky session goal.
	ActionGoal Action = "goal"
	// ActionUsage opens the session token/cost usage panel.
	ActionUsage Action = "usage"
	// ActionCopy copies the last assistant reply to the clipboard.
	ActionCopy Action = "copy"
	// ActionCustom runs a user-defined command from a markdown file.
	ActionCustom Action = "custom"
)

// Command describes a single slash command entry.
type Command struct {
	// Name is the canonical command name without the leading "/".
	Name string
	// Aliases are alternative names that map to the same action.
	Aliases []string
	// Description is a short human-readable description shown in /help.
	Description string
	// Action is the action performed when the command is matched.
	Action Action
	// Custom is true for user-defined commands loaded from markdown files.
	Custom bool
	// ArgumentHint is shown in autocomplete for custom commands (e.g. "[package]").
	ArgumentHint string
}

// Built-in command names, aliases, and help text live in slash_builtins.go.

// Registry holds built-in slash commands plus optional user-defined commands.
type Registry struct {
	custom       map[string]customcmd.Command
	conflicts    []string
	loadWarnings []string
}

// NewRegistry creates a registry with the given custom commands.
// Custom commands that collide with built-in names are skipped and recorded
// as conflicts.
func NewRegistry(custom []customcmd.Command) *Registry {
	r := &Registry{custom: make(map[string]customcmd.Command)}
	r.SetCustom(custom)
	return r
}

// SetCustom replaces the user-defined commands in the registry.
func (r *Registry) SetCustom(custom []customcmd.Command) {
	builtinNames := builtinNameSet()

	next := make(map[string]customcmd.Command, len(custom))
	var conflicts []string

	for _, c := range custom {
		name := normalize(c.Name)
		if name == "" {
			continue
		}
		if builtinNames[name] {
			conflicts = append(conflicts, name)
			continue
		}
		next[name] = c
	}

	r.custom = next
	r.conflicts = conflicts
}

// SetLoadWarnings records non-fatal warnings from command file loading.
func (r *Registry) SetLoadWarnings(warnings []string) {
	r.loadWarnings = slices.Clone(warnings)
}

// Conflicts returns custom command names skipped because they match built-ins.
func (r *Registry) Conflicts() []string {
	return slices.Clone(r.conflicts)
}

// LoadWarnings returns warnings from parsing command files on disk.
func (r *Registry) LoadWarnings() []string {
	return slices.Clone(r.loadWarnings)
}

// Custom returns the user-defined command for name, if registered.
func (r *Registry) Custom(name string) (customcmd.Command, bool) {
	c, ok := r.custom[normalize(name)]
	return c, ok
}

// All returns built-in commands followed by custom commands (sorted by name).
func (r *Registry) All() []Command {
	out := slices.Clone(all)
	names := make([]string, 0, len(r.custom))
	for name := range r.custom {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		c := r.custom[name]
		out = append(out, customToSlash(c))
	}
	return out
}

// Parse matches text against built-in and custom command names and aliases.
func (r *Registry) Parse(text string) (Command, bool) {
	cmd, _, ok := r.ParseWithArgs(text)
	return cmd, ok
}

// ParseWithArgs splits a slash command into the matched command and trailing
// arguments. Matching is case-insensitive; the leading "/" is optional.
func (r *Registry) ParseWithArgs(text string) (Command, string, bool) {
	name, args, ok := splitCommandInput(text)
	if !ok {
		return Command{}, "", false
	}

	for _, cmd := range all {
		if name == cmd.Name {
			return cmd, args, true
		}
		for _, alias := range cmd.Aliases {
			if name == alias {
				return cmd, args, true
			}
		}
	}

	if c, ok := r.custom[name]; ok {
		return customToSlash(c), args, true
	}

	return Command{}, "", false
}

// Filter returns commands whose name or alias shares the given prefix.
func (r *Registry) Filter(prefix string) []Command {
	return r.Autocomplete(prefix)
}

// Autocomplete returns commands whose name or alias shares the given prefix.
func (r *Registry) Autocomplete(prefix string) []Command {
	if strings.TrimSpace(prefix) == "/" {
		return r.All()
	}

	p, argsPrefix := autocompletePrefix(prefix)
	if p == "" {
		return []Command{}
	}

	matches := []Command{}
	for _, cmd := range all {
		if strings.HasPrefix(cmd.Name, p) {
			matches = append(matches, cmd)
			continue
		}
		for _, alias := range cmd.Aliases {
			if strings.HasPrefix(alias, p) {
				matches = append(matches, cmd)
				break
			}
		}
	}

	names := make([]string, 0, len(r.custom))
	for name := range r.custom {
		if strings.HasPrefix(name, p) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		matches = append(matches, customToSlash(r.custom[name]))
	}

	if argsPrefix != "" {
		matches = filterByArgumentHint(matches, argsPrefix)
	}

	return matches
}

// IsSlash reports whether text looks like a slash command, i.e. starts with "/".
func IsSlash(text string) bool {
	return strings.HasPrefix(strings.TrimSpace(text), "/")
}

func customToSlash(c customcmd.Command) Command {
	desc := c.Description
	if desc == "" {
		desc = "Custom command"
	}
	return Command{
		Name:         c.Name,
		Description:  desc,
		Action:       ActionCustom,
		Custom:       true,
		ArgumentHint: c.ArgumentHint,
	}
}

func builtinNameSet() map[string]bool {
	names := make(map[string]bool, len(all)*2)
	for _, cmd := range all {
		names[cmd.Name] = true
		for _, alias := range cmd.Aliases {
			names[alias] = true
		}
	}
	return names
}

func splitCommandInput(text string) (name, args string, ok bool) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", "", false
	}

	if strings.HasPrefix(trimmed, "/") {
		rest := strings.TrimSpace(trimmed[1:])
		if rest == "" {
			return "", "", false
		}
		parts := strings.SplitN(rest, " ", 2)
		name = normalize(parts[0])
		if name == "" {
			return "", "", false
		}
		if len(parts) == 2 {
			args = parts[1]
		}
		return name, args, true
	}

	name = normalize(trimmed)
	if name == "" {
		return "", "", false
	}
	return name, "", true
}

func autocompletePrefix(prefix string) (commandPrefix, argsPrefix string) {
	p := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(prefix), "/"))
	if p == "" {
		return "", ""
	}
	parts := strings.SplitN(p, " ", 2)
	commandPrefix = strings.ToLower(parts[0])
	if len(parts) == 2 {
		argsPrefix = strings.TrimSpace(parts[1])
	}
	return commandPrefix, argsPrefix
}

func filterByArgumentHint(matches []Command, argsPrefix string) []Command {
	if argsPrefix == "" {
		return matches
	}
	var filtered []Command
	lowerArgs := strings.ToLower(argsPrefix)
	for _, cmd := range matches {
		if cmd.ArgumentHint == "" {
			filtered = append(filtered, cmd)
			continue
		}
		if strings.Contains(strings.ToLower(cmd.ArgumentHint), lowerArgs) {
			filtered = append(filtered, cmd)
		}
	}
	return filtered
}

// normalize strips a leading "/" and surrounding whitespace, then lowercases.
func normalize(s string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "/")))
}
