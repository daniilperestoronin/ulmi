// Package permission implements the multi-level permission system that governs
// which tool calls the agent is allowed to execute.
//
// Priority chain (highest to lowest):
//  1. SessionMode hard-gate — plan/ask deny mutating tools (cannot be overridden).
//  2. Rules      — pattern-based rules from config; first match wins.
//  3. Agent tools — per-tool overrides from the active agent config.
//  4. Preset     — accept_edits / dont_ask baselines.
//  5. Global     — permissions.tools[name], then mcp.<server>.permissions,
//     then category (bash / edit).
//  6. Default    — hardcoded per tool type (bash / webfetch / websearch /
//     write / edit / delete / patch → Ask; everything else → Allow).
//  7. Session grants — if the result is Ask and a session grant matches, Allow.
//     Grants never override Deny or the hard-gate.
package permission

import (
	"maps"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

// BuiltinTools is the ordered list of built-in tools shown in /permissions
// and used as the default tools map keys.
var BuiltinTools = []string{
	"read", "glob", "grep", "list",
	"write", "edit", "delete", "patch",
	"bash", "task",
	"todo_read", "todo_write", "skill",
	"webfetch", "websearch", "question",
}

// Level represents the permission decision for a tool action.
type Level int

const (
	// Allow means the action is permitted without confirmation.
	Allow Level = iota
	// Ask means the action requires explicit user confirmation before proceeding.
	Ask
	// Deny means the action is blocked entirely.
	Deny
)

// String returns the canonical allow/ask/deny token for l.
func (l Level) String() string {
	switch l {
	case Allow:
		return "allow"
	case Ask:
		return "ask"
	case Deny:
		return "deny"
	default:
		return "unknown"
	}
}

// ParseLevel converts a string to a Level.
// Empty string maps to Ask (conservative default).
// Unrecognised values map to Ask as well.
func ParseLevel(s string) Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "allow":
		return Allow
	case "deny":
		return Deny
	case "ask", "":
		return Ask
	default:
		return Ask
	}
}

// Evaluator evaluates permission for tool calls using the priority chain.
type Evaluator struct {
	rules      []config.PermissionRule
	agentTools map[string]string // tool name → level string
	global     config.PermissionsConfig
	mcp        map[string]config.MCPServerConfig // mcp.<server>.permissions
	mode       SessionMode
	preset     Preset
	grants     *SessionGrants
}

// New creates an Evaluator from config.
// agentTools is the Tools map from the active AgentConfig (may be nil).
func New(perms config.PermissionsConfig, agentTools map[string]string) *Evaluator {
	return &Evaluator{
		rules:      perms.Rules,
		agentTools: agentTools,
		global:     perms,
		mode:       ModeBuild,
		preset:     ParsePreset(perms.Preset),
	}
}

// SetMode updates the session capability mode (build/plan/ask).
func (e *Evaluator) SetMode(mode SessionMode) {
	if e == nil {
		return
	}
	e.mode = mode
}

// Mode returns the current session mode.
func (e *Evaluator) Mode() SessionMode {
	if e == nil {
		return ModeBuild
	}
	return e.mode
}

// SetPreset updates the approval preset.
func (e *Evaluator) SetPreset(preset Preset) {
	if e == nil {
		return
	}
	e.preset = preset
}

// Preset returns the current approval preset.
func (e *Evaluator) Preset() Preset {
	if e == nil {
		return PresetManual
	}
	return e.preset
}

// SetSessionGrants attaches in-memory session allow patterns.
func (e *Evaluator) SetSessionGrants(g *SessionGrants) {
	if e == nil {
		return
	}
	e.grants = g
}

// SessionGrants returns the attached session grant store, if any.
func (e *Evaluator) SessionGrants() *SessionGrants {
	if e == nil {
		return nil
	}
	return e.grants
}

// Config returns a copy of the underlying permissions config (globals + rules).
func (e *Evaluator) Config() config.PermissionsConfig {
	if e == nil {
		return config.PermissionsConfig{}
	}
	cfg := e.global
	cfg.Rules = cloneRules(e.rules)
	cfg.Tools = cloneToolsMap(e.global.Tools)
	cfg.Preset = string(e.preset)
	return cfg
}

// Evaluate returns the permission Level for a tool call.
//
//   - toolName is the tool's unique identifier (e.g. "bash", "edit").
//   - subject is the primary string being acted upon: the shell command for bash,
//     the file path for file-system tools.
func (e *Evaluator) Evaluate(toolName, subject string) Level {
	if e == nil {
		return Allow
	}

	// SessionMode hard-gate — plan/ask cannot be overridden by allow rules.
	if e.mode.IsReadonly() && IsMutatingTool(toolName) {
		return Deny
	}

	level := e.matchLevel(toolName, subject)

	// Session grants only suppress Ask — never override Deny.
	if level == Ask && e.grants != nil && e.grants.Allows(toolName, subject) {
		return Allow
	}

	// dont_ask: never prompt — treat Ask as Deny.
	if e.preset == PresetDontAsk && level == Ask {
		return Deny
	}
	return level
}

func (e *Evaluator) matchLevel(toolName, subject string) Level {
	level := Ask
	found := false

	for _, rule := range e.rules {
		if ls := matchingRuleLevel(toolName, subject, rule.Pattern, ruleLevelFor(rule, toolName)); ls != "" {
			level = ParseLevel(ls)
			found = true
			break
		}
	}
	if found {
		return level
	}
	if ls, ok := e.agentTools[toolName]; ok && ls != "" {
		return ParseLevel(ls)
	}
	if e.preset == PresetAcceptEdits && IsEditTool(toolName) {
		return Allow
	}
	if ls := globalLevelFor(toolName, e.global); ls != "" {
		return ParseLevel(ls)
	}
	if ls := mcpLevelFor(toolName, e.mcp); ls != "" {
		return ParseLevel(ls)
	}
	return defaultLevel(toolName)
}

// ruleLevelFor returns the level string for toolName from a PermissionRule.
// Per-tool rule.Tools wins; then bash → rule.Bash; edit tools → rule.Edit.
func ruleLevelFor(rule config.PermissionRule, toolName string) string {
	if ls := mapLevel(rule.Tools, toolName); ls != "" {
		return ls
	}
	if toolName == "bash" {
		return rule.Bash
	}
	if IsEditTool(toolName) {
		return rule.Edit
	}
	return ""
}

// globalLevelFor returns the configured global level string for toolName.
// permissions.tools[name] wins over category defaults (bash / edit).
func globalLevelFor(toolName string, cfg config.PermissionsConfig) string {
	if ls := mapLevel(cfg.Tools, toolName); ls != "" {
		return ls
	}
	if toolName == "bash" {
		return cfg.Bash
	}
	if IsEditTool(toolName) {
		return cfg.Edit
	}
	return ""
}

// EffectiveToolLevel returns the configured global level string for toolName
// (tools map → category → hardcoded default), without rules/agent/preset.
func EffectiveToolLevel(cfg config.PermissionsConfig, toolName string) string {
	if ls := globalLevelFor(toolName, cfg); ls != "" {
		return strings.ToLower(strings.TrimSpace(ls))
	}
	return defaultLevel(toolName).String()
}

// defaultLevel returns the hardcoded fallback for a tool.
// bash / webfetch / websearch / write / edit / delete / patch → Ask.
// everything else → Allow.
func defaultLevel(toolName string) Level {
	switch toolName {
	case "bash", "webfetch", "websearch", "write", "edit", "delete", "patch":
		return Ask
	default:
		return Allow
	}
}

func mapLevel(m map[string]string, toolName string) string {
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[toolName])
}

func cloneToolsMap(m map[string]string) map[string]string {
	return maps.Clone(m)
}

func cloneRules(rules []config.PermissionRule) []config.PermissionRule {
	if rules == nil {
		return nil
	}
	out := make([]config.PermissionRule, len(rules))
	for i, r := range rules {
		out[i] = r
		out[i].Tools = cloneToolsMap(r.Tools)
	}
	return out
}
