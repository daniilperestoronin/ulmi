package agent

// Sub-agent execute path: worktree isolation, graded run, model/tool resolve.

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/task"
	"github.com/daniilperestoronin/ulmi/internal/worktree"
)

func (r *Runtime) execute(ctx context.Context, req TaskRequest) (string, error) {
	wtPath := r.worktreePath(req)
	if wtPath != "" {
		return r.executeInWorkspace(ctx, req, wtPath)
	}
	return r.executeInner(ctx, req, r.workspace)
}

func (r *Runtime) worktreePath(req TaskRequest) string {
	if !req.Worktree {
		return ""
	}
	return worktree.DefaultPath(r.workspace, session.NewID())
}

func (r *Runtime) executeInWorkspace(ctx context.Context, req TaskRequest, wtPath string) (string, error) {
	if !worktree.IsGitRepoContext(ctx, r.workspace) {
		return "", fmt.Errorf("subagent: worktree requires a git repository")
	}
	branch := "ulmi/subagent-" + session.NewID()[:8]
	created, err := worktree.CreateContext(ctx, r.workspace, branch, wtPath)
	if err != nil {
		return "", err
	}
	defer func() { _ = worktree.RemoveContext(ctx, r.workspace, created) }()
	return r.executeInner(ctx, req, created)
}

func (r *Runtime) executeInner(ctx context.Context, req TaskRequest, workspace string) (string, error) {
	// Ensure nested task tool calls see this agent's nesting depth.
	ctx = task.WithDepth(ctx, req.Depth+1)
	jobID := taskmgr.JobIDFromContext(ctx)
	agentName := req.Agent
	if agentName == "" {
		agentName = "general"
	}
	ctx = permission.WithJobMeta(ctx, jobID, agentName)
	taskmgr.ReportProgress(ctx, "starting", req.Agent)
	def, model, provider, tools, err := r.resolve(req)
	if err != nil {
		return "", err
	}
	systemPrompt := BuildSystemPromptForWorkspace(def, tools, workspace)

	if req.Grade {
		impl := r.engineRunner(engineRunnerOpts{
			Provider:     provider,
			Model:        model,
			Tools:        tools,
			SystemPrompt: systemPrompt,
			Depth:        req.Depth,
			Workspace:    workspace,
			AgentName:    agentName,
		})
		verifierDef, ok := r.catalog.Lookup("verifier")
		if !ok {
			verifierDef = verifierSubagent()
		}
		vTools := BuildTools(verifierDef, r.allTools)
		vPrompt := BuildSystemPromptForWorkspace(verifierDef, vTools, workspace)
		vModel, vProvider := r.resolveModelForDef(verifierDef, req)
		verifier := r.engineRunner(engineRunnerOpts{
			Provider:     vProvider,
			Model:        vModel,
			Tools:        vTools,
			SystemPrompt: vPrompt,
			Depth:        req.Depth,
			Workspace:    workspace,
			AgentName:    "verifier",
		})
		rubric := def.Rubric
		if rubric == "" {
			rubric = verifierDef.Rubric
		}
		return GradedRun(ctx, impl, verifier, r.buildPrompt(req), rubric, defaultGraderRounds)
	}

	runner := r.engineRunner(engineRunnerOpts{
		Provider:     provider,
		Model:        model,
		Tools:        tools,
		SystemPrompt: systemPrompt,
		Depth:        req.Depth,
		Workspace:    workspace,
		HistoryJSON:  req.resumeHistory,
		AgentName:    agentName,
	})
	return runner.Run(ctx, r.buildPrompt(req))
}

func (r *Runtime) resolve(req TaskRequest) (Def, string, llm.Provider, *tool.Registry, error) {
	def := r.resolveDef(req)
	if r.taskPolicy != nil && req.Agent != "" && !r.taskPolicy.Allow(req.Agent) {
		return Def{}, "", nil, nil, fmt.Errorf("subagent: task permission denied for agent %q", req.Agent)
	}

	model, provider := r.resolveModelForDef(def, req)
	tools := r.buildToolsForDef(def)
	return def, model, provider, tools, nil
}

func (r *Runtime) resolveDef(req TaskRequest) Def {
	if req.Agent != "" {
		if d, ok := r.catalog.Lookup(req.Agent); ok {
			return d
		}
	}
	// Default general-purpose sub-agent inherits parent config.
	return Def{
		Name:         "general",
		Description:  "General-purpose sub-agent",
		Mode:         ModeBuild,
		SystemPrompt: r.defaultPrompt,
		Source:       "runtime-default",
	}
}

func (r *Runtime) resolveModelForDef(def Def, req TaskRequest) (string, llm.Provider) {
	model := r.resolveModel(req)
	if req.Model == "" {
		model = r.configuredModelFor(def, model)
	}
	provider := r.provider
	if r.llmReg != nil {
		if p, err := r.llmReg.ProviderFor(model); err == nil {
			provider = p
		}
	}
	return model, provider
}

func (r *Runtime) configuredModelFor(def Def, fallback string) string {
	if def.Model != "" {
		return def.Model
	}
	if def.ModelGroup != "" && r.llmReg != nil {
		if resolved, ok := r.llmReg.ResolveModel(def.ModelGroup); ok {
			return resolved
		}
	}
	if r.cfg == nil {
		return fallback
	}
	if ac, ok := r.cfg.Agents.Get(def.Name); ok && ac.Model != "" {
		return ac.Model
	}
	if def.PreferCheapModel() && r.cfg.Agents.CheapModel != "" {
		return r.cfg.Agents.CheapModel
	}
	return fallback
}

func (r *Runtime) resolveModel(req TaskRequest) string {
	if req.Model != "" {
		return req.Model
	}
	return r.model
}

func (r *Runtime) buildToolsForDef(def Def) *tool.Registry {
	if def.Readonly && len(def.AllowedTools) == 0 {
		def.AllowedTools = []string{"read", "glob", "grep", "list"}
		def.PermPolicy = configReadonly()
	}
	tools := BuildTools(def, r.allTools)
	// Always clone before attaching a per-job permission checker so we never
	// mutate the shared parent registry.
	if tools == r.allTools || tools == nil {
		if r.allTools == nil {
			return tool.NewRegistry()
		}
		tools = r.allTools.Clone()
	} else {
		tools = tools.Clone()
	}
	r.attachPermissionChecker(tools, def)
	return tools
}

// attachPermissionChecker wires Ask/Deny evaluation for sub-agent tools.
// When an AskBridge is configured, Ask prompts route to the parent TUI.
func (r *Runtime) attachPermissionChecker(tools *tool.Registry, def Def) {
	if tools == nil || r == nil {
		return
	}
	var global config.PermissionsConfig
	if r.cfg != nil {
		global = r.cfg.Permissions
	}
	eval := permission.MergePermPolicy(global, def.PermPolicy)
	if r.cfg != nil {
		eval.SetMCP(r.cfg.MCP)
	}
	eval.SetSessionGrants(r.sessionGrants)
	tools.SetPermissionChecker(permission.NewSubagentChecker(permission.CheckerConfig{
		Eval:   eval,
		Bridge: r.askBridge,
	}))
}

// SetAskBridge attaches the permission Ask router used by background sub-agents.
func (r *Runtime) SetAskBridge(b *permission.AskBridge) {
	if r != nil {
		r.askBridge = b
	}
}

// AskBridge returns the configured permission ask bridge, if any.
func (r *Runtime) AskBridge() *permission.AskBridge {
	if r == nil {
		return nil
	}
	return r.askBridge
}

func (r *Runtime) buildPrompt(req TaskRequest) string {
	var sb strings.Builder
	sb.WriteString(req.Prompt)
	if len(req.Context.Files) > 0 {
		sb.WriteString("\n\nRelevant files:\n")
		for _, f := range req.Context.Files {
			sb.WriteString("- ")
			sb.WriteString(f)
			sb.WriteByte('\n')
		}
	}
	if len(req.Context.Constraints) > 0 {
		sb.WriteString("\nConstraints:\n")
		for _, c := range req.Context.Constraints {
			sb.WriteString("- ")
			sb.WriteString(c)
			sb.WriteByte('\n')
		}
	}
	if req.Context.ParentSummary != "" {
		sb.WriteString("\nParent context:\n")
		sb.WriteString(req.Context.ParentSummary)
	}
	return sb.String()
}

type engineRunnerOpts struct {
	Provider     llm.Provider
	Model        string
	Tools        *tool.Registry
	SystemPrompt string
	Depth        int
	Workspace    string
	HistoryJSON  string
	AgentName    string
}

func (r *Runtime) engineRunner(opts engineRunnerOpts) *SteerableRunner {
	loops := r.maxLoops
	for range opts.Depth {
		loops = max(loops/2, 3)
	}
	eng := NewEngine(opts.Provider, opts.Model).
		WithTools(opts.Tools).
		WithMaxLoops(loops).
		WithModelLimits(r.modelLimits(opts.Model)).
		WithCache(r.cacheFor(opts.Provider, opts.AgentName))
	if opts.SystemPrompt != "" {
		eng = eng.WithSystemPrompt(opts.SystemPrompt)
	}
	if hist, err := taskmgr.DecodeHistory(opts.HistoryJSON); err == nil && len(hist) > 0 {
		eng = eng.WithHistory(hist)
	}
	return &SteerableRunner{engine: eng, workspace: opts.Workspace}
}

func (r *Runtime) modelLimits(model string) (maxTokens, contextWindow int) {
	if r == nil || r.llmReg == nil || model == "" {
		return 0, 0
	}
	info, ok := r.llmReg.ModelInfo(model)
	if !ok {
		return 0, 0
	}
	return info.MaxOutput, info.ContextWindow
}

func (r *Runtime) cacheFor(provider llm.Provider, agentName string) llm.CacheConfig {
	if r == nil || r.cfg == nil {
		return llm.CacheConfig{}
	}
	id := ""
	if provider != nil {
		id = provider.ID()
	}
	return llm.CacheFromConfig(r.cfg.ResolveCache(id, agentName))
}

// BuildSystemPromptForWorkspace is like BuildSystemPromptForAgent but uses an
// explicit workspace root instead of os.Getwd().
func BuildSystemPromptForWorkspace(def Def, tools *tool.Registry, workspace string) string {
	cwd := workspace
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			cwd = "unknown"
		}
	}

	var sb strings.Builder
	if def.SystemPrompt != "" {
		sb.WriteString(def.SystemPrompt)
		sb.WriteString("\n\n")
		_, _ = fmt.Fprintf(&sb, "Working directory: %s\n\n", cwd)
	} else {
		switch def.Mode {
		case ModePlan:
			sb.WriteString("You are Ulmi in **plan** mode — a read-only AI assistant for code analysis and planning.\n\n")
		default:
			sb.WriteString("You are Ulmi, an AI coding assistant running in the terminal.\n\n")
		}
		_, _ = fmt.Fprintf(&sb, "Working directory: %s\n\n", cwd)
	}
	sb.WriteString("Stay inside the Working directory. Do not inspect parent or sibling ")
	sb.WriteString("directories unless the user explicitly asks. Ulmi is this assistant's ")
	sb.WriteString("name, not a repository to clone or explore elsewhere.\n\n")

	if tools != nil {
		writeToolIndex(&sb, tools)
	}
	return sb.String()
}

// EngineRunnerFactory is kept for backward compatibility with tests.
func EngineRunnerFactory(
	provider llm.Provider,
	model string,
	tools *tool.Registry,
	systemPrompt string,
	maxLoops int,
) task.RunnerFactory {
	rt := NewRuntime(RuntimeConfig{
		Provider:      provider,
		Model:         model,
		AllTools:      tools,
		DefaultPrompt: systemPrompt,
		MaxLoops:      maxLoops,
		Catalog:       NewSubagentCatalog(nil),
	})
	return rt.TaskRunnerFactory()
}

// Run implements task.Runner by forwarding the prompt to Engine.Send.
func (e *Engine) Run(ctx context.Context, prompt string) (string, error) {
	return e.Send(ctx, prompt)
}

// BuildTaskToolDescription builds the task tool description including visible
// sub-agents from the catalog.
func BuildTaskToolDescription(catalog *SubagentCatalog) string {
	base := task.BaseDescription(task.MaxDepth)
	if catalog == nil {
		return base
	}
	lines := catalog.DescriptionLines()
	if len(lines) == 0 {
		return base
	}
	return base + "\n\nAvailable sub-agents:\n" + strings.Join(lines, "\n")
}

// BuildTaskToolSchema returns the JSON schema for the task tool.
func BuildTaskToolSchema() string {
	return string(task.DefaultSchema())
}
