package agent

import (
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// Mode classifies the operational capabilities of an agent.
type Mode string

const (
	// ModeBuild grants full access: all tools, shell commands (with confirmation).
	ModeBuild Mode = "build"
	// ModePlan is read-only: exploration and analysis only, no file modification.
	ModePlan Mode = "plan"
	// ModeAsk is read-only Q&A without the plan ritual.
	ModeAsk Mode = "ask"
	// ModeCustom is used for user-defined agents loaded from configuration.
	ModeCustom Mode = "custom"
)

// Def describes a built-in or user-defined agent configuration.
type Def struct {
	// Name is the unique identifier used with --agent and in the TUI picker.
	Name string
	// Description is shown in the agents picker overlay.
	Description string
	// Mode categorises the agent's capabilities.
	Mode Mode
	// AllowedTools lists tool names available to this agent.
	// A nil slice means all tools registered in the global registry are available.
	AllowedTools []string
	// PermPolicy overrides the global permission configuration for this agent.
	// Fields left empty fall through to the global config and then to defaults.
	PermPolicy config.PermissionsConfig

	// SystemPrompt is an explicit system prompt (takes precedence over the
	// auto-generated one built from Mode and tool list).
	// For user-defined agents this is the body of the agent's markdown file.
	SystemPrompt string

	// Model is the preferred model for this agent ("provider/model" format).
	// Overrides the global default when non-empty.
	Model string
	// ModelGroup is the preferred model group for this agent.
	// Ignored when Model is set.
	ModelGroup string

	// Source describes where this definition came from.
	// "builtin" for built-in agents; otherwise the absolute path of the .md file.
	Source string

	// Subagent marks this definition as invokable via the task tool.
	Subagent bool
	// Background defaults this subagent to async execution when the task tool
	// omits an explicit background flag.
	Background bool
	// Readonly restricts the subagent to read-only tools when AllowedTools is nil.
	Readonly bool
	// Hidden hides the subagent from autocomplete lists.
	Hidden bool
	// Rubric is an optional grading rubric used by the grader loop.
	Rubric string
}

// Built-in agent definitions.
var (
	// BuildDef is the full-featured coding agent.
	BuildDef = Def{
		Name:         "build",
		Description:  "Full-featured coding agent: reads, creates, and modifies files; runs shell commands (with confirmation).",
		Mode:         ModeBuild,
		AllowedTools: nil, // all registered tools
		PermPolicy: config.PermissionsConfig{
			Bash: "ask", // shell commands require user confirmation
		},
		Source: "builtin",
	}

	// PlanDef is the read-only planning and analysis agent.
	PlanDef = Def{
		Name:         "plan",
		Description:  "Read-only planning agent: explores the codebase and explains changes without modifying files or running commands.",
		Mode:         ModePlan,
		AllowedTools: []string{"read", "glob", "grep", "list", "webfetch", "websearch", "question"},
		PermPolicy: config.PermissionsConfig{
			Edit: "deny", // no file modifications
			Bash: "deny", // no shell commands
		},
		Source: "builtin",
	}

	// AskDef is the read-only Q&A agent (no plan ritual).
	AskDef = Def{
		Name:         "ask",
		Description:  "Read-only Q&A agent: answers questions about the codebase without modifying files or producing a formal plan.",
		Mode:         ModeAsk,
		AllowedTools: []string{"read", "glob", "grep", "list", "webfetch", "websearch", "question"},
		PermPolicy: config.PermissionsConfig{
			Edit: "deny",
			Bash: "deny",
		},
		Source: "builtin",
	}
)

// builtins maps agent names to their definitions in registration order.
var builtins = map[string]Def{
	BuildDef.Name: BuildDef,
	PlanDef.Name:  PlanDef,
	AskDef.Name:   AskDef,
}

// builtinOrder defines the stable display order for the agents picker.
var builtinOrder = []string{BuildDef.Name, PlanDef.Name, AskDef.Name}

// Lookup returns a built-in agent definition by name.
// The second return value is false when name is not a built-in agent.
func Lookup(name string) (Def, bool) {
	def, ok := builtins[name]
	return def, ok
}

// All returns all built-in agent definitions in stable display order.
func All() []Def {
	out := make([]Def, 0, len(builtinOrder))
	for _, name := range builtinOrder {
		out = append(out, builtins[name])
	}
	return out
}

// BuildTools returns a Registry containing only the tools permitted for def.
// When def.AllowedTools is nil, all is returned unchanged (no copy overhead).
func BuildTools(def Def, all *tool.Registry) *tool.Registry {
	if def.AllowedTools == nil {
		return all
	}
	reg := tool.NewRegistry()
	for _, name := range def.AllowedTools {
		if t, ok := all.Get(name); ok {
			reg.Register(t)
		}
	}
	return reg
}

// BuildToolsIntersect returns tools from BuildTools(def, all) that also appear
// in only. When only is nil/empty, BuildTools is returned unchanged.
func BuildToolsIntersect(def Def, all *tool.Registry, only []string) *tool.Registry {
	base := BuildTools(def, all)
	if len(only) == 0 || base == nil {
		return base
	}
	reg := tool.NewRegistry()
	for _, name := range only {
		if t, ok := base.Get(name); ok {
			reg.Register(t)
		}
	}
	return reg
}
