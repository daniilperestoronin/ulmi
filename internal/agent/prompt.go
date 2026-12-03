// Package agent provides agent configuration, system prompt generation, and the
// non-interactive conversation engine.
package agent

import (
	"fmt"
	"sort"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// unknownWorkspace is the placeholder used when no workspace root is pinned.
const unknownWorkspace = "unknown"

// BuildSystemPrompt constructs the system prompt for the default (build) agent
// pinned to workspace. It tells the model its role, the working directory, and
// the tools it may use. An empty workspace renders as "unknown".
func BuildSystemPrompt(tools *tool.Registry, workspace string) string {
	return BuildSystemPromptForAgent(BuildDef, tools, workspace)
}

func writeWorkspacePolicy(sb *strings.Builder, cwd string) {
	_, _ = fmt.Fprintf(sb, "Working directory: %s\n\n", cwd)
	sb.WriteString("Stay inside this Working directory. Do not inspect parent or sibling ")
	sb.WriteString("directories unless the user explicitly asks. \"Ulmi\" is this assistant's ")
	sb.WriteString("name — not a separate project to clone or explore elsewhere.\n\n")
}

func writeModePreamble(sb *strings.Builder, def Def, cwd string) {
	if def.SystemPrompt != "" {
		// User-defined agent: use the custom prompt from the markdown body,
		// then append context (cwd + tool list) so the model knows where it is.
		sb.WriteString(def.SystemPrompt)
		sb.WriteString("\n\n")
		writeWorkspacePolicy(sb, cwd)
		return
	}
	// Built-in agent: fully auto-generated prompt.
	switch def.Mode {
	case ModePlan:
		sb.WriteString("You are Ulmi in **plan** mode — a read-only AI assistant for code analysis and planning.\n\n")
		sb.WriteString("Your role:\n")
		sb.WriteString("- Explore and understand the codebase using the available read-only tools.\n")
		sb.WriteString("- Describe proposed changes precisely and concisely WITHOUT modifying any files.\n")
		sb.WriteString("- Produce actionable plans, summaries, and explanations.\n")
		sb.WriteString("- If asked to modify files, explain what you would do instead of doing it.\n\n")
	case ModeAsk:
		sb.WriteString("You are Ulmi in **ask** mode — a read-only AI assistant for answering questions.\n\n")
		sb.WriteString("Your role:\n")
		sb.WriteString("- Answer questions using read-only tools only.\n")
		sb.WriteString("- Prefer concise, direct answers grounded in the codebase.\n")
		sb.WriteString("- Do NOT modify files, run shell commands, or produce a formal implementation plan ritual.\n")
		sb.WriteString("- If asked to implement changes, outline the idea briefly and suggest switching to build or plan mode.\n\n")
	default: // ModeBuild and ModeCustom
		sb.WriteString("You are Ulmi, an AI coding assistant running in the terminal.\n\n")
		sb.WriteString("Your role:\n")
		sb.WriteString("- Understand the user's request fully before acting.\n")
		sb.WriteString("- Use tools to read, create, and modify files as needed.\n")
		sb.WriteString("- Prefer targeted edits over large rewrites.\n")
		sb.WriteString("- Verify your changes with read or list after editing.\n\n")
	}
	writeWorkspacePolicy(sb, cwd)
}

func writeToolGuidance(sb *strings.Builder, def Def, tools *tool.Registry) {
	if tools == nil || len(tools.Tools()) == 0 {
		return
	}
	writeToolIndex(sb, tools)
	switch def.Mode {
	case ModePlan, ModeAsk:
		sb.WriteString("Always use these tools to explore the codebase before answering.\n")
		sb.WriteString("For \"what's in this directory\" / listing a folder, call `list` directly.\n")
		sb.WriteString("Start with `list` to understand project structure.\n")
		sb.WriteString("Use `grep` and `glob` to locate relevant files and symbols.\n")
		sb.WriteString("Do not repeat an identical tool call with the same arguments; reuse the earlier result.\n")
		sb.WriteString("When a directory has only a few files and the user asks what is in them, ")
		sb.WriteString("`read` those files directly.\n")
	default:
		sb.WriteString("IMPORTANT: You MUST use tool calls (function calling) to perform actions. ")
		sb.WriteString("NEVER describe, simulate, or pretend to execute a tool in plain text. ")
		sb.WriteString("If you need to run a command — emit a tool call; do NOT write the output yourself.\n")
		sb.WriteString("For \"what's in this directory\" / listing a folder, call `list` directly; ")
		sb.WriteString("do not spawn a sub-agent.\n")
		sb.WriteString("Never use `bash` with `ls`, `find`, `tree`, or `dir` to list directories — use `list` ")
		sb.WriteString("(it includes file sizes and modification times).\n")
		sb.WriteString("Do not repeat an identical tool call with the same arguments; reuse the earlier result.\n")
		sb.WriteString("When a directory has only a few files and the user asks what is in them, ")
		sb.WriteString("`read` those files directly; do not spawn explore.\n")
		sb.WriteString("For greenfield create/scaffold tasks (new files in an empty or near-empty ")
		sb.WriteString("directory), implement directly with `write`/`edit`; do not spawn explore.\n")
		sb.WriteString("When exploring an existing project, start with `list` to see what files exist.\n")
		sb.WriteString("Use `glob` and `grep` to locate files and symbols efficiently.\n")
	}
}

// BuildSystemPromptForAgent constructs a system prompt tailored to def, pinned
// to the workspace root captured by the caller (never os.Getwd at render time,
// so the prompt is byte-stable across turns).
//
// When def.SystemPrompt is non-empty (set by user-defined agents via markdown
// body), it is used as-is.  The working-directory line and tool list are
// appended after the custom prompt so the model is always aware of its context.
//
// For built-in agents (SystemPrompt == "") the prompt is fully auto-generated.
// An empty workspace renders as "unknown".
func BuildSystemPromptForAgent(def Def, tools *tool.Registry, workspace string) string {
	cwd := workspace
	if cwd == "" {
		cwd = unknownWorkspace
	}

	var sb strings.Builder
	writeModePreamble(&sb, def, cwd)
	writeToolGuidance(&sb, def, tools)
	sb.WriteString("\nWhen the user runs a command with the `!` prefix, the output appears in ")
	sb.WriteString("<user_shell> blocks in the conversation. Treat that output as ground truth ")
	sb.WriteString("from the user's terminal.\n")
	return sb.String()
}

// writeToolIndex lists tool names plus a one-line summary. Full tool docs live
// in the provider tools[] payload; embedding description.md here doubled the
// empty-session context (~12k tokens).
func writeToolIndex(sb *strings.Builder, tools *tool.Registry) {
	if tools == nil || len(tools.Tools()) == 0 {
		return
	}
	list := tools.Tools()
	sort.Slice(list, func(i, j int) bool {
		return list[i].Name() < list[j].Name()
	})
	sb.WriteString("Available tools:\n\n")
	for _, t := range list {
		_, _ = fmt.Fprintf(sb, "- **%s**: %s\n", t.Name(), firstLine(t.Description()))
	}
	sb.WriteString("\n")
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	return s
}
