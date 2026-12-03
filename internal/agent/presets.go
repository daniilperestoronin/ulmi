package agent

import "github.com/daniilperestoronin/ulmi/internal/config"

// BuiltinSubagents returns built-in sub-agent presets always available
// regardless of user-defined agents.
func BuiltinSubagents() []Def {
	return []Def{
		exploreSubagent(),
		implementerSubagent(),
		verifierSubagent(),
		bashRunnerSubagent(),
		lspExploreSubagent(),
	}
}

func exploreSubagent() Def {
	return Def{
		Name: "explore",
		Description: "Multi-hop read-only research inside an existing multi-file codebase " +
			"(locate symbols, map flows across files). Do not use for greenfield create/" +
			"scaffold tasks, empty directories, or a single directory listing — the parent " +
			"should call list/write/edit instead.",
		Mode: ModePlan,
		AllowedTools: []string{
			"read", "glob", "grep", "list", "task", "task_steer", "task_cancel",
			"webfetch", "websearch", "question",
			"lsp_definition", "lsp_references", "lsp_hover", "lsp_symbols",
		},
		PermPolicy: configReadonly(),
		SystemPrompt: "You are an exploration sub-agent for multi-hop research. " +
			"Answer the assigned prompt with a concise summary. Prefer targeted " +
			"glob/grep/read over recursively listing every directory. " +
			"Stay inside the Working directory; do not list parent or sibling projects, " +
			"and do not clone repositories unless the prompt explicitly asks. " +
			"Ulmi is the assistant product name — not a project to fetch or explore " +
			"unless that is the Working directory. " +
			"Do not walk the whole tree unless the prompt requires it. " +
			"Do not modify files — use the task tool to spawn implementer/verifier " +
			"only when follow-up implementation or verification is needed.",
		Subagent: true,
		Source:   "builtin-subagent",
	}
}

func implementerSubagent() Def {
	return Def{
		Name:         "implementer",
		Description:  "Implements focused code changes. Use for self-contained implementation tasks.",
		Mode:         ModeBuild,
		AllowedTools: nil, // all tools
		PermPolicy: config.PermissionsConfig{
			Bash: "ask",
		},
		SystemPrompt: "You are an implementation sub-agent. Complete the assigned task fully. " +
			"Make minimal, targeted changes and verify with read or tests when possible.",
		Subagent: true,
		Source:   "builtin-subagent",
	}
}

func verifierSubagent() Def {
	return Def{
		Name:        "verifier",
		Description: "Read-only verifier that grades work against a rubric. Use after implementation.",
		Mode:        ModePlan,
		AllowedTools: []string{
			"read", "glob", "grep", "list", "bash",
		},
		PermPolicy: config.PermissionsConfig{
			Edit: "deny",
			Bash: "ask",
		},
		SystemPrompt: "You are a verification sub-agent. Evaluate the work against the provided rubric. " +
			"Respond with PASS or FAIL on the first line, then list findings.",
		Subagent: true,
		Readonly: true,
		Rubric:   "All requirements met; tests pass; no new TODOs; no public API breakage.",
		Source:   "builtin-subagent",
	}
}

func bashRunnerSubagent() Def {
	return Def{
		Name: "bash-runner",
		Description: "Runs shell commands in isolation when output is verbose or long-running. " +
			"Do not use for a simple directory listing — the parent should call list instead.",
		Mode: ModeBuild,
		AllowedTools: []string{
			"bash", "read", "glob", "grep", "list",
		},
		PermPolicy: config.PermissionsConfig{
			Bash: "ask",
			Edit: "deny",
		},
		SystemPrompt: "You are a shell execution sub-agent. Run the requested commands and " +
			"return a concise summary of results. Stay inside the Working directory; " +
			"do not cd to parent/sibling projects or clone repositories unless the " +
			"prompt explicitly asks. Do not edit files.",
		Subagent: true,
		Source:   "builtin-subagent",
	}
}

func lspExploreSubagent() Def {
	return Def{
		Name:        "lsp-explore",
		Description: "LSP-powered codebase exploration using symbols, definitions, and diagnostics.",
		Mode:        ModePlan,
		AllowedTools: []string{
			"read", "glob", "grep", "list",
			"lsp_definition", "lsp_references", "lsp_hover",
			"lsp_symbols", "lsp_call_hierarchy",
		},
		PermPolicy: configReadonly(),
		SystemPrompt: "You are an LSP exploration sub-agent. Use LSP tools to navigate the codebase. " +
			"Return structured findings with file paths and symbol names.",
		Subagent: true,
		Hidden:   true,
		Source:   "builtin-subagent",
	}
}

func configReadonly() config.PermissionsConfig {
	return config.PermissionsConfig{
		Edit: "deny",
		Bash: "deny",
	}
}

// PreferCheapModel reports whether this sub-agent should use agents.cheap_model
// when it has no explicit model of its own.
func (d Def) PreferCheapModel() bool {
	switch d.Name {
	case "explore", "verifier", "bash-runner", "lsp-explore":
		return true
	default:
		return false
	}
}
