package tui

import (
	"context"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/mention"
	"github.com/daniilperestoronin/ulmi/internal/mention/index"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/slash"
	"github.com/daniilperestoronin/ulmi/internal/snapshot"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	tuichrome "github.com/daniilperestoronin/ulmi/internal/tui/chrome"
	"github.com/daniilperestoronin/ulmi/internal/tui/fileopener"
	"github.com/daniilperestoronin/ulmi/internal/tui/keymap"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
)

var applyOpt = func(a App, opt Option) App {
	if opt != nil {
		opt(&a)
	}
	return a
}

// WithTools attaches the full tool registry to the App.
func WithTools(t *tool.Registry) Option {
	return func(a *App) {
		a.deps.allTools = t
		a.deps.tools = agent.BuildTools(a.deps.agentDef, t)
	}
}

// WithSlashRegistry attaches a slash command registry. Nil is replaced with
// an empty built-in registry so App.slashReg is never nil after New.
func WithSlashRegistry(r *slash.Registry) Option {
	return func(a *App) {
		if r == nil {
			r = slash.NewRegistry(nil)
		}
		a.slashReg = r
	}
}

var slashRegistry = func(a App) *slash.Registry {
	if a.slashReg != nil {
		return a.slashReg
	}
	return slash.NewRegistry(nil)
}

// WithAgent configures the active agent, filtering the tool registry and
// updating the status bar. Call after WithTools so allTools is already set.
// Runtime agent switches (slash / picker) go through handleAgentSelected,
// not this Option.
func WithAgent(def agent.Def) Option {
	return func(a *App) {
		a.deps.agentDef = def
		a.status.Agent = def.Name
		if a.deps.allTools != nil {
			a.deps.tools = agent.BuildTools(def, a.deps.allTools)
		}
	}
}

// WithAgentRegistry attaches a pre-populated agent.Registry that includes both
// built-in and user-defined agents. When set, the agents picker and agent
// switching use this registry instead of the global built-ins only.
func WithAgentRegistry(reg *agent.Registry) Option {
	return func(a *App) { a.deps.agentReg = reg }
}

// WithSkillCatalog attaches the skill catalog used for lazy prompt injection.
func WithSkillCatalog(c *skill.Catalog) Option {
	return func(a *App) { a.deps.skillCatalog = c }
}

// WithPermissionEvaluator attaches a permission evaluator.
// Passing nil disables permission checking (everything is allowed).
func WithPermissionEvaluator(eval *permission.Evaluator) Option {
	return func(a *App) { a.perm.Eval = eval }
}

// WithSystemPrompt prepends a system message to the conversation history.
func WithSystemPrompt(prompt string) Option {
	return func(a *App) {
		if prompt != "" {
			a.sess.History = append([]llm.Message{{Role: llm.RoleSystem, Content: prompt}}, a.sess.History...)
		}
	}
}

// WithConfig applies TUI configuration (leader key, keybindings, show_thinking).
func WithConfig(cfg config.TUIConfig) Option {
	return func(a *App) {
		a.km = keymap.Load(cfg)
		a.showThinking = cfg.IsShowThinking()
		a.chat.SetToolOutputCompact(cfg.IsToolOutputCompact())
		depth := cfg.StatusDirDepth
		if depth <= 0 {
			depth = 4
		}
		a.status.DirDepth = depth
		a.fileOpener = fileopener.Config{Command: cfg.FileOpener.Command, Editor: cfg.FileOpener.Editor}
		a.shellMode = cfg.ShellMode
	}
}

// WithShell sets the login-shell path used for bash-card and terminal labels.
func WithShell(path string) Option {
	return func(a *App) {
		a.loginShell = config.ShellName(path)
		a.chat.SetShellName(a.loginShell)
	}
}

// shellDisplayName returns the login-shell label, defaulting to "sh".
var shellDisplayName = func(a App) string {
	if a.loginShell != "" {
		return a.loginShell
	}
	return "sh"
}

// WithDir sets the working directory shown in the left section of the status bar.
func WithDir(dir string) Option {
	return func(a *App) {
		a.status.Dir = dir
		a.chat.SetCwd(dir)
	}
}

// WithTheme sets the initial UI theme by name; unknown names fall back to Mocha.
func WithTheme(name string) Option {
	return func(a *App) {
		*a = applyTheme(*a, theme.LoadOrDefaultFrom(a.deps.themes, name))
	}
}

// WithThemes injects the theme catalog the /themes picker reads.
func WithThemes(themes []theme.Theme) Option {
	return func(a *App) { a.deps.themes = themes }
}

// WithParentContext roots App.Context at parent so SIGTERM cancels in-flight I/O.
func WithParentContext(parent context.Context) Option {
	return func(a *App) {
		if parent == nil {
			return
		}
		if a.cancelApp != nil {
			a.cancelApp()
		}
		ctx, cancel := context.WithCancel(parent)
		a.appCtx, a.cancelApp = ctx, cancel
	}
}

var applyTheme = func(a App, pal theme.Theme) App {
	a.th = pal
	return a
}

var applyThemeByName = func(a App, name string) App {
	t, ok := theme.Lookup(a.deps.themes, name)
	if !ok {
		t, ok = theme.Load(name)
	}
	if !ok {
		return a
	}
	return applyTheme(a, t)
}

// WithSessionStore attaches a session persistence store.
// Pass nil to run without persistence (no auto-save).
func WithSessionStore(store session.Store) Option {
	return func(a *App) { a.sess.Store = store }
}

// WithSnapshotManager attaches a snapshot.Manager that enables /undo and /redo.
// Pass nil to disable snapshot support (default). Prefer WithSnapshotOpen so
// session switches can rebind the manager.
func WithSnapshotManager(mgr *snapshot.Manager) Option {
	return func(a *App) {
		a.deps.snapshotMgr = mgr
		if mgr != nil && a.deps.snapshotSID == "" {
			a.deps.snapshotSID = ephemeralSnapshotSID
		}
	}
}

// WithSnapshotOpen injects the composition-root factory used to open a
// per-session snapshot manager. A nil OpenFunc disables undo (tests).
func WithSnapshotOpen(open snapshot.OpenFunc) Option {
	return func(a *App) { a.deps.snapshotOpen = open }
}

// WithModelInfo attaches pricing and context-window metadata for the active model.
// When set, the status bar shows context usage as a percentage of the window,
// and session cost is calculated after each LLM response.
func WithModelInfo(info llm.ModelInfo) Option {
	return func(a *App) {
		a.sess.ModelInfo = info
		a.status.ContextWindow = info.ContextWindow
		*a = refreshContextUsed(*a)
	}
}

// WithAutoCompact sets the token threshold above which the conversation history
// is automatically compacted. Pass 0 to disable (default).
func WithAutoCompact(threshold int) Option {
	return func(a *App) { a.sess.AutoCompactTokens = threshold }
}

// WithCache sets prompt-caching options forwarded on every LLM request.
func WithCache(cache llm.CacheConfig) Option {
	return func(a *App) { a.deps.promptCache = cache }
}

// WithCustomCommandNotices surfaces custom-command load warnings and built-in
// name conflicts as chat tool messages at startup.
func WithCustomCommandNotices(warnings, conflicts []string) Option {
	return func(a *App) {
		for _, n := range tuichrome.CustomCommandNotices(warnings, conflicts) {
			a.chat.AddMessage("tool", n)
		}
	}
}

// WithFileIndex attaches a pre-built file index used to provide @-mention
// autocomplete. Pass nil to disable @-mention autocompletion.
func WithFileIndex(idx *index.Index) Option {
	return func(a *App) {
		a.deps.fileIndex = idx
		a.overlay.ResetAtPicker()
	}
}

// WithMentionResolver attaches the resolver used to read file/directory
// contents when @-mentions are present in a sent message.
func WithMentionResolver(r *mention.Resolver) Option {
	return func(a *App) { a.deps.mentionResolver = r }
}

// WithMCPManager attaches the MCP server manager for runtime status and control.
func WithMCPManager(m *mcp.Manager) Option {
	return func(a *App) {
		a.deps.mcpManager = m
		rebuildPermEval(*a)
		*a = updateMCPStatus(*a)
	}
}

// WithTaskManager attaches the sub-agent job manager and starts event listening.
func WithTaskManager(m *taskmgr.Manager) Option {
	return func(a *App) {
		a.deps.taskMgr = m
		if ev, on := proj.StartTaskListen(a.Context(), m, a.chrome.TaskListenOn); ev != nil {
			a.chrome.TaskEvents = ev
			a.chrome.TaskListenOn = on
		}
		if m != nil {
			model := ""
			if a.deps != nil {
				model = a.deps.model
			}
			sid := ""
			if a.sess != nil {
				sid = a.sess.ID
			}
			m.SetLogAttrs(proj.TaskLogAttrs(sid, model)...)
			if sid != "" {
				m.SetParentSession(sid)
				_ = m.SyncSession(a.Context(), sid) // hydrate jobs; error is not actionable at option apply
			}
		}
	}
}

var syncSubagentSession = func(a App) {
	model := ""
	if a.deps != nil {
		model = a.deps.model
	}
	sid := ""
	if a.sess != nil {
		sid = a.sess.ID
	}
	proj.BindTaskMgr(a.Context(), a.deps.taskMgr, sid, model)
}

// WithSession loads an existing session into the App, replacing the current
// history and chat view. Typically called when resuming via --continue or
// --session.
func WithSession(s *session.Session) Option {
	return func(a *App) {
		a.sess.LoadFrom(s)
		*a = applySessionUsageTotals(*a)
		if s.Model != "" {
			a.deps.model = s.Model
			a.status.Model = s.Model
		}
		if a.deps.snapshotMgr != nil {
			_ = a.deps.snapshotMgr.Close() // session switch discards the previous journal
			a.deps.snapshotMgr = nil
		}
		a.deps.snapshotSID = ""
		*a = ensureSnapshotManager(*a)
		a.chat.Clear()
		proj.RebuildChatFromHistory(&a.chat, s.Messages)
		proj.ApplyTurnUsage(&a.chat, s.Turns)
		syncSubagentSession(*a)
	}
}
