package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/spf13/cobra"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/lsp"
	mcppkg "github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/prompthistory"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	questiontool "github.com/daniilperestoronin/ulmi/internal/tool/tools/question"
	"github.com/daniilperestoronin/ulmi/internal/tui"
)

// newTUICmd wires the interactive TUI as the default action when ulmi is
// invoked without a subcommand.
func newTUICmd() *cobra.Command {
	var (
		modelFlag    string
		agentFlag    string
		sessionFlag  string
		continueFlag bool
	)

	cmd := &cobra.Command{
		Use:   "tui",
		Short: "Launch the interactive TUI (default when no subcommand is given)",
		// Hidden so it doesn't clutter the help output; the root RunE below
		// already forwards to this command when no args are supplied.
		Hidden: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return launchTUI(cmd.Context(), launchOpts{
				model:        modelFlag,
				agent:        agentFlag,
				sessionID:    sessionFlag,
				continueFlag: continueFlag,
			})
		},
	}

	cmd.Flags().StringVarP(&modelFlag, "model", "m", "", "model to use (e.g. ollama/qwen3)")
	cmd.Flags().StringVar(&agentFlag, "agent", "build", "agent to use (build|plan|ask)")
	cmd.Flags().StringVar(&sessionFlag, "session", "", "session ID to resume")
	cmd.Flags().BoolVar(&continueFlag, "continue", false, "continue the most recent session")

	return cmd
}

// launchOpts collects all optional overrides for launchTUI.
type launchOpts struct {
	model        string
	agent        string
	sessionID    string
	continueFlag bool
}

// launchTUI resolves config + provider and starts the BubbleTea program.
// ctx is the cobra command context (SIGINT/SIGTERM from main); it cancels
// bootstrap I/O such as MCP Connect. After tui.New, session resume uses
// app.Context(), which lives until quit.
func launchTUI(ctx context.Context, opts launchOpts) error { //nolint:funlen // composition root: linear wiring of config, providers, session, and TUI
	created, path, err := config.EnsureGlobalConfig()
	if err != nil {
		return fmt.Errorf("ensure global config: %w", err)
	}
	if created {
		slog.InfoContext(ctx, "created default global config", "path", path)
	}

	cfg, warns, err := config.Load(config.LoadOptions{})
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	logCloser, err := logger.Setup(cfg.Logging)
	if err != nil {
		slog.WarnContext(ctx, "logger setup", "err", err)
	}
	defer logger.Close(logCloser)

	for _, w := range warns {
		slog.WarnContext(ctx, w)
	}

	if opts.model != "" {
		cfg.Model = opts.model
	}

	// Build agent registry (built-ins + user-defined agents from disk).
	agentReg := buildAgentRegistry(ctx)

	// Resolve the initial agent definition.
	agentDef := agent.BuildDef
	if opts.agent != "" {
		if def, ok := agentReg.Lookup(opts.agent); ok {
			agentDef = def
		} else {
			slog.WarnContext(ctx, "unknown agent, falling back to \"build\"", "agent", opts.agent)
		}
	}

	// Build LLM registry and resolve the concrete model to launch with.
	reg := buildRegistry(cfg)
	model, err := resolveTUIModel(ctx, cfg, opts, agentDef, reg)
	if err != nil {
		return err
	}

	provider, err := reg.ProviderFor(model)
	if err != nil {
		return fmt.Errorf("%w\n\nTip: make sure Ollama is running or set a valid model with --model", err)
	}

	slog.InfoContext(ctx, "starting TUI", "model", model, "agent", agentDef.Name)

	// Determine the working directory (used for snapshot boundaries and skill matching).
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("working directory: %w", err)
	}

	// Load skills and build a lazy-loading catalog for prompt enrichment.
	allSkills, globMatched := loadSkills(ctx, cwd)
	skillCatalog := skill.NewCatalog(allSkills, globMatched)

	// Load user-defined slash commands from project and global directories.
	slashReg := loadCustomCommands(ctx, cwd)

	allTools := buildToolRegistry(cfg)
	registerSkillTool(allTools, skillCatalog)

	questionBridge := permission.NewQuestionBridge()
	allTools.Register(questiontool.New(questionBridge))

	agentToolPerms := map[string]string(nil)
	if ac, ok := cfg.Agents.Get(agentDef.Name); ok {
		agentToolPerms = ac.Tools
	}
	sessionMode := permission.ParseSessionMode(cfg.Permissions.DefaultMode)
	promptTools := agent.BuildTools(agentDef, allTools)
	if sessionMode.IsReadonly() {
		promptTools = agent.BuildToolsIntersect(agentDef, allTools, permission.ReadonlyTools)
	}
	systemPrompt := agent.BuildSystemPromptForWorkspace(agentDef, promptTools, cwd)

	// Open persistence stores (best-effort; the TUI still runs when nil).
	store, promptStore := openTUIStores(ctx, cfg)

	subSetup := buildSubagentSetup(subagentSetupInput{
		Cfg:          cfg,
		Reg:          reg,
		Provider:     provider,
		Model:        model,
		AllTools:     allTools,
		AgentReg:     agentReg,
		SystemPrompt: systemPrompt,
		Workspace:    cwd,
		Store:        store,
	})

	// Connect MCP servers (best-effort: failures are warnings, not fatal).
	// Use the cobra ctx so Ctrl+C during startup aborts in-flight dials.
	mcpManager := mcppkg.NewManager(allTools)
	mcpManager.SetConfigPath("ulmi.yaml")
	mcpManager.Connect(ctx, cfg.MCP)
	if err := ctx.Err(); err != nil {
		mcpManager.Close(ctx)
		return err
	}

	// Experimental LSP integration: enabled by ULMI_EXPERIMENTAL_LSP=true.
	lspManager := maybeStartLSP(ctx, cwd, allTools)

	// Load custom themes from ~/.config/ulmi/themes/ (best-effort).
	customThemes := loadThemeCatalog(ctx)

	app := tui.New(provider, model, reg, tui.WithParentContext(ctx))
	// File index for @-mention autocomplete; Build uses the TUI lifetime ctx.
	fileIndex, mentionResolver := buildMentionSupport(app.Context(), cwd, cfg.Mentions) //nolint:contextcheck // App.Context() is quit-scoped; New roots it at Background, not cobra ctx

	tuiOpts := []tui.Option{
		tui.WithSlashRegistry(slashReg),
		tui.WithTools(allTools),
		tui.WithAgent(agentDef),
		tui.WithAgentRegistry(agentReg),
		tui.WithSkillCatalog(skillCatalog),
		tui.WithPermissionsConfig(cfg.Permissions, agentToolPerms),
		tui.WithAgentToolPermsLookup(func(name string) map[string]string {
			if ac, ok := cfg.Agents.Get(name); ok {
				return ac.Tools
			}
			return nil
		}),
		tui.WithSystemPrompt(systemPrompt),
		tui.WithMCPManager(mcpManager),
		tui.WithTaskManager(subSetup.manager), //nolint:contextcheck // Option uses App.Context(); New roots it at Background, not cobra ctx
		tui.WithAskBridge(subSetup.askBridge),
		tui.WithQuestionBridge(questionBridge),
		tui.WithSessionGrants(subSetup.sessionGrants),
		tui.WithConfig(cfg.TUI),
		tui.WithShell(cfg.Shell),
		tui.WithThemes(customThemes),
		tui.WithTheme(cfg.TUI.Theme),
		tui.WithDir(cwd),
		tui.WithSnapshotOpen(snapshotOpener(cfg.Snapshots)),
		tui.WithFileIndex(fileIndex),
		tui.WithMentionResolver(mentionResolver),
		tui.WithCache(llm.CacheFromConfig(cfg.ResolveCache(provider.ID(), agentDef.Name))),
		tui.WithPromptHistory(promptStore, cfg.TUI.PromptHistory), //nolint:contextcheck // prompt-history Open/reload ctx is epic 1.3
		tui.WithCustomCommandNotices(slashReg.LoadWarnings(), slashReg.Conflicts()),
	}
	if info, ok := reg.ModelInfo(model); ok {
		tuiOpts = append(tuiOpts, tui.WithModelInfo(info))
	}
	if cfg.Sessions.AutoCompactTokens > 0 {
		tuiOpts = append(tuiOpts, tui.WithAutoCompact(cfg.Sessions.AutoCompactTokens))
	}
	if store != nil {
		tuiOpts = append(tuiOpts, tui.WithSessionStore(store))
	}
	app = applyTUIOptions(app, tuiOpts...)
	app = tui.SyncSystemPrompt(app)

	// Resume a specific session or the most recent one.
	app, err = resumeTUISession(app, opts, store) //nolint:contextcheck // Load/List use App.Context(); session wiring does not take cobra ctx
	if err != nil {
		return err
	}

	return runTUIProgram(ctx, app, cfg.TUI, tuiResources{
		lsp:    lspManager,
		mcp:    mcpManager,
		store:  store,
		prompt: promptStore,
	})
}

// openTUIStores opens the session and prompt-history stores on a best-effort
// basis; either may be nil when its backend is unavailable.
func openTUIStores(ctx context.Context, cfg *config.Config) (session.Store, prompthistory.Store) {
	store, err := session.OpenContext(ctx, cfg.Sessions)
	if err != nil {
		slog.WarnContext(ctx, "session store unavailable", "err", err)
		store = nil
	}
	promptStore, err := prompthistory.OpenContext(ctx, cfg.TUI.PromptHistory)
	if err != nil {
		slog.WarnContext(ctx, "prompt history store unavailable", "err", err)
		promptStore = nil
	}
	return store, promptStore
}

// tuiResources bundles the closable services created for a TUI run so they can
// be torn down together after the program exits.
type tuiResources struct {
	lsp    *lsp.Manager
	mcp    *mcppkg.Manager
	store  session.Store
	prompt prompthistory.Store
}

// resumeTUISession loads a prior session into app when --session or --continue
// was given. A missing --session id is a hard error; --continue failures are
// non-fatal warnings.
func resumeTUISession(app tui.App, opts launchOpts, store session.Store) (tui.App, error) {
	if store == nil {
		return app, nil
	}
	switch {
	case opts.sessionID != "":
		sess, err := store.Load(app.Context(), opts.sessionID)
		if err != nil {
			return app, fmt.Errorf("load session %q: %w", opts.sessionID, err)
		}
		return applyTUIOptions(app, tui.WithSession(sess)), nil
	case opts.continueFlag:
		ctx := tui.LogContext(app)
		sessions, err := store.List(ctx, session.ListOptions{Limit: 1})
		if err != nil {
			slog.WarnContext(ctx, "list sessions failed", "err", err)
		}
		if err == nil && len(sessions) > 0 {
			return applyTUIOptions(app, tui.WithSession(sessions[0])), nil
		}
	}
	return app, nil
}

func applyTUIOptions(app tui.App, opts ...tui.Option) tui.App {
	for _, opt := range opts {
		if opt != nil {
			opt(&app)
		}
	}
	return app
}

const tuiShutdownTimeout = 5 * time.Second

func loadThemeCatalog(ctx context.Context) []theme.Theme {
	custom, err := theme.LoadCustomThemes(theme.DefaultThemesDir())
	if err != nil {
		slog.WarnContext(ctx, "load custom themes", "err", err)
	}
	return theme.Catalog(custom)
}

// runTUIProgram runs the Bubble Tea program, tears down services, and prints
// the exit dump on a clean exit. tea.WithContext(ctx) stops the loop on
// SIGTERM; MCP/LSP Close uses a short independent ctx because cobra ctx is
// already cancelled then.
func runTUIProgram(ctx context.Context, app tui.App, tuiCfg config.TUIConfig, res tuiResources) error {
	finalModel, err := tea.NewProgram(app, tea.WithContext(ctx)).Run()
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), tuiShutdownTimeout)
	defer cancel()
	if res.lsp != nil {
		res.lsp.Close(shutdownCtx)
	}
	res.mcp.Close(shutdownCtx)
	if res.store != nil {
		_ = res.store.Close() // local sqlite; close error is not actionable at process exit
	}
	if res.prompt != nil {
		_ = res.prompt.Close() // local sqlite; close error is not actionable at process exit
	}
	if err != nil {
		return fmt.Errorf("run tui: %w", err)
	}
	writeExitDump(os.Stdout, tuiCfg, finalModel)
	return nil
}

// resolveTUIModel picks the concrete model id to launch with. It starts from
// cfg.Model (falling back to a local default), applies agent-level model /
// model_group overrides from both config and the agent definition, and expands
// a top-level model group to its first concrete model. cfg.Model is updated to
// match the returned model.
func resolveTUIModel(ctx context.Context, cfg *config.Config, opts launchOpts, agentDef agent.Def, reg *llm.Registry) (string, error) {
	model := cfg.Model
	if model == "" {
		// Fall back to a sensible local default so the TUI can still launch.
		model = "ollama/qwen3-coder"
		cfg.Model = model
	}

	// Apply agent-level model / model_group override from config (if any).
	if agentCfg, ok := cfg.Agents.Get(agentDef.Name); ok && opts.model == "" {
		switch {
		case agentCfg.Model != "":
			model = agentCfg.Model
			cfg.Model = model
		case agentCfg.ModelGroup != "":
			if resolved, ok := reg.ResolveModel(agentCfg.ModelGroup); ok && resolved != "" {
				model = resolved
				cfg.Model = model
			} else {
				slog.WarnContext(ctx, "agent model_group could not be resolved",
					"agent", agentDef.Name, "model_group", agentCfg.ModelGroup)
			}
		}
	}

	// Agent-level model / model_group from the agent Def itself (user-defined).
	if opts.model == "" {
		switch {
		case agentDef.Model != "":
			if _, err := reg.ProviderFor(agentDef.Model); err == nil {
				model = agentDef.Model
				cfg.Model = model
			}
		case agentDef.ModelGroup != "" && reg.IsGroup(agentDef.ModelGroup):
			if resolved, ok := reg.ResolveModel(agentDef.ModelGroup); ok && resolved != "" {
				model = resolved
				cfg.Model = model
			}
		}
	}

	// If the top-level model is a group name, resolve it to the first concrete model.
	if reg.IsGroup(model) {
		resolved, ok := reg.ResolveModel(model)
		if !ok || resolved == "" {
			return "", fmt.Errorf("model_group %q has no models configured", model)
		}
		model = resolved
		cfg.Model = model
	}
	return model, nil
}
