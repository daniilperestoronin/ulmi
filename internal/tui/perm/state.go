// Package perm owns the session permission model and confirm queue. App holds
// *State and applies chrome from Outcome; this package must not import
// parent tui.
package perm

import (
	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tui/turn"
)

// State groups the session's permission model: the live evaluator, the
// mutable base config, per-agent tool overrides and the current mode/preset.
//
// App holds *State (never nil after New) so the already-shared eval/maps
// stay aliased across Bubble Tea copies of App. Mutate fields through the
// pointer; do not replace a.perm.
type State struct {
	// Eval is the live permission evaluator (nil = allow everything).
	Eval *permission.Evaluator
	// Grants holds Always-session allow patterns for this TUI run.
	Grants *permission.SessionGrants
	// Base is the session-mutable permissions config (globals + rules).
	Base config.PermissionsConfig
	// AgentTools is agents.<name>.tools (tool → allow|ask|deny).
	AgentTools map[string]string
	// LookupAgentTools resolves agents.<name>.tools on profile switch.
	LookupAgentTools func(string) map[string]string
	// Mode is build|plan|ask (capability mode, orthogonal to agent profile).
	Mode permission.SessionMode
	// Preset is manual|accept_edits|dont_ask.
	Preset permission.Preset
	// Pending is the in-flight permission confirm queue (Ask-level tools).
	Pending         *Pending
	QuestionBridge  *permission.QuestionBridge
	PendingQuestion *permission.QuestionRequest
	AskBridge       *permission.AskBridge
	PendingSubAsk   *permission.AskRequest
}

// Pending tracks the queued confirm-dialog state.
type Pending struct {
	ToAsk    []turn.AskItem
	Idx      int
	Approved []llm.ToolCall
	Results  []tool.Result
}

// New allocates the default permission model. New always uses this so
// App.perm is never nil after construction.
func New() *State {
	return &State{
		Mode:   permission.ModeBuild,
		Preset: permission.PresetManual,
		Grants: permission.NewSessionGrants(),
	}
}

// RebuildEval merges global + agent PermPolicy + agents.<name>.tools and
// applies the current session mode / preset / MCP server permissions.
// agentPolicy and mcp are passed in so State does not read App or Deps.
func (p *State) RebuildEval(agentPolicy config.PermissionsConfig, mcp map[string]config.MCPServerConfig) {
	if p == nil {
		return
	}
	tools := p.AgentTools
	if tools == nil {
		tools = map[string]string{}
	}
	eval := permission.MergePermPolicyWithTools(p.Base, agentPolicy, tools)
	eval.SetMode(p.Mode)
	eval.SetPreset(p.Preset)
	if p.Grants == nil {
		p.Grants = permission.NewSessionGrants()
	}
	eval.SetSessionGrants(p.Grants)
	if mcp != nil {
		eval.SetMCP(mcp)
	}
	p.Eval = eval
}

// MCPConfigs is the live MCP server map (nil-safe).
func MCPConfigs(mgr *mcp.Manager) map[string]config.MCPServerConfig {
	if mgr == nil {
		return nil
	}
	return mgr.Configs()
}

// SessionGrants returns the in-memory always-allow store for this permission
// bucket. The zero State has no grants.
func (p *State) SessionGrants() *permission.SessionGrants {
	if p == nil {
		return nil
	}
	return p.Grants
}

// ApplyConfig stores the session-mutable policy and preset. Call RebuildEval
// afterwards with the current agent policy and MCP configs.
func (p *State) ApplyConfig(cfg config.PermissionsConfig, preset permission.Preset) {
	if p == nil {
		return
	}
	p.Base = clone(cfg)
	p.Preset = preset
}

// Configure stores the base permissions config and per-agent tool overrides
// used when rebuilding the evaluator on agent/mode switches.
func (p *State) Configure(perms config.PermissionsConfig, agentTools map[string]string) {
	if p == nil {
		return
	}
	p.Base = clone(perms)
	p.AgentTools = cloneStringMap(agentTools)
	p.Preset = permission.ParsePreset(perms.Preset)
	if perms.DefaultMode != "" {
		p.SetMode(permission.ParseSessionMode(perms.DefaultMode))
	}
	if p.Mode == "" {
		p.SetMode(permission.ModeBuild)
	}
}

// SetMode stores a parsed capability mode. Tools, eval, and chrome stay on App.
func (p *State) SetMode(mode permission.SessionMode) {
	if p == nil {
		return
	}
	p.Mode = permission.ParseSessionMode(string(mode))
}

// CycleMode advances build → plan → ask and returns the new mode.
func (p *State) CycleMode() permission.SessionMode {
	p.SetMode(permission.CycleSessionMode(p.Mode))
	return p.Mode
}

// ToolsForMode returns the agent tool registry intersected with the session mode.
func (p *State) ToolsForMode(def agent.Def, all *tool.Registry) *tool.Registry {
	if all == nil {
		return nil
	}
	if p != nil && p.Mode.IsReadonly() {
		return agent.BuildToolsIntersect(def, all, permission.ReadonlyTools)
	}
	return agent.BuildTools(def, all)
}

// OverlayConfig is the permissions overlay snapshot (live eval config + preset).
func (p *State) OverlayConfig() (config.PermissionsConfig, permission.Preset) {
	if p == nil {
		return config.PermissionsConfig{}, permission.PresetManual
	}
	cfg := p.Base
	preset := permission.PresetManual
	if p.Eval != nil {
		cfg = p.Eval.Config()
	}
	if p.Preset != "" {
		preset = p.Preset
	}
	return cfg, preset
}

// BuiltinSessionMode maps built-in profile names onto session modes so /mode
// and Shift+Tab share the same build → plan → ask vocabulary.
func BuiltinSessionMode(name string) (permission.SessionMode, bool) {
	switch name {
	case "build":
		return permission.ModeBuild, true
	case "plan":
		return permission.ModePlan, true
	case "ask":
		return permission.ModeAsk, true
	default:
		return "", false
	}
}
