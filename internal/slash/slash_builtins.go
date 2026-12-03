package slash

// all is the registry of every built-in slash command.
var all = []Command{
	{
		Name:        "help",
		Description: "Show all commands and keybindings",
		Action:      ActionHelp,
	},
	{
		Name:        "new",
		Aliases:     []string{"clear"},
		Description: "Start a new session, clearing the current conversation",
		Action:      ActionNew,
	},
	{
		Name:         "model",
		Description:  "Switch model (picker, or /model provider/id)",
		Action:       ActionModel,
		ArgumentHint: "[provider/model]",
	},
	{
		Name:        "mode",
		Description: "Open the mode picker (build / plan / ask + custom)",
		Action:      ActionMode,
	},
	{
		Name:        "agents",
		Description: "Browse sub-agent jobs across sessions",
		Action:      ActionAgents,
	},
	{
		Name:         "attach",
		Description:  "Attach to a sub-agent by short or full job ID",
		Action:       ActionAttach,
		ArgumentHint: "<id>",
	},
	{
		Name:         "export-subtask",
		Description:  "Export a sub-agent transcript by job ID",
		Action:       ActionExportSubtask,
		ArgumentHint: "<id>",
	},
	{
		Name:        "details",
		Description: "Toggle the session-statistics details panel",
		Action:      ActionDetails,
	},
	{
		Name:        "status",
		Description: "Show session status: model, agent, mode, context, permissions, MCP",
		Action:      ActionStatus,
	},
	{
		Name:        "context",
		Description: "Show context-window usage breakdown and compact headroom",
		Action:      ActionContext,
	},
	{
		Name:        "thinking",
		Description: "Toggle display of reasoning/thinking blocks in messages",
		Action:      ActionThinking,
	},
	{
		Name:        "tool-output",
		Aliases:     []string{"tools-output"},
		Description: "Toggle compact vs full tool result bodies in the chat",
		Action:      ActionToolOutput,
	},
	{
		Name:        "exit",
		Aliases:     []string{"quit", "q"},
		Description: "Exit ulmi (confirms if a generation is in progress)",
		Action:      ActionExit,
	},
	{
		Name:        "init",
		Description: "Create a starter ulmi.yaml in the current directory",
		Action:      ActionInit,
	},
	{
		Name:        "sessions",
		Aliases:     []string{"resume"},
		Description: "Browse and resume past sessions",
		Action:      ActionSessions,
	},
	{
		Name:        "compact",
		Aliases:     []string{"summarize"},
		Description: "Summarise the conversation to reduce context size",
		Action:      ActionCompact,
	},
	{
		Name:        "export",
		Description: "Export the current session to JSON or Markdown",
		Action:      ActionExport,
	},
	{
		Name:        "themes",
		Description: "Browse and switch themes",
		Action:      ActionThemes,
	},
	{
		Name:        "editor",
		Aliases:     []string{"edit"},
		Description: "Open full-screen editor to compose a long prompt (ctrl+x e: open $EDITOR)",
		Action:      ActionEditor,
	},
	{
		Name:        "undo",
		Description: "Undo the last file mutation (edit/write/delete)",
		Action:      ActionUndo,
	},
	{
		Name:        "redo",
		Description: "Re-apply the last undone file mutation",
		Action:      ActionRedo,
	},
	{
		Name:        "mcp",
		Description: "View and manage MCP server connections",
		Action:      ActionMCP,
	},
	{
		Name:        "diff",
		Description: "Interactive diff viewer (git changes and per-turn edits)",
		Action:      ActionDiff,
	},
	{
		Name:        "skills",
		Description: "Browse and invoke workspace skills",
		Action:      ActionSkills,
	},
	{
		Name:        "tasks",
		Aliases:     []string{"subagents", "bg"},
		Description: "Monitor background sub-agent jobs",
		Action:      ActionTasks,
	},
	{
		Name:        "ps",
		Aliases:     []string{"shells", "bashes"},
		Description: "List and attach to running shell sessions (bash / !)",
		Action:      ActionPs,
	},
	{
		Name:        "batch",
		Description: "Fan-out parallel sub-agents (e.g. /batch explore --glob '*.go' audit each)",
		Action:      ActionBatch,
	},
	{
		Name:         "plan",
		Description:  "Switch to plan mode (read-only research + plan); optional prompt",
		Action:       ActionPlan,
		ArgumentHint: "[prompt]",
	},
	{
		Name:         "ask",
		Description:  "Switch to ask mode (read-only Q&A); optional prompt",
		Action:       ActionAsk,
		ArgumentHint: "[prompt]",
	},
	{
		Name:        "build",
		Description: "Switch to build mode (full tools)",
		Action:      ActionBuild,
	},
	{
		Name:        "permissions",
		Aliases:     []string{"perms"},
		Description: "Edit permission preset, globals, and rules",
		Action:      ActionPermissions,
	},
	{
		Name:        "fork",
		Description: "Clone the current session into a new parallel branch",
		Action:      ActionFork,
	},
	{
		Name:         "goal",
		Description:  "Set, show, or clear the session goal (/goal clear)",
		Action:       ActionGoal,
		ArgumentHint: "[text|clear]",
	},
	{
		Name:        "usage",
		Aliases:     []string{"cost"},
		Description: "Show session token usage and estimated cost",
		Action:      ActionUsage,
	},
	{
		Name:        "copy",
		Description: "Copy the last assistant reply to the clipboard",
		Action:      ActionCopy,
	},
}
