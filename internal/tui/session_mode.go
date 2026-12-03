package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	tuichrome "github.com/daniilperestoronin/ulmi/internal/tui/chrome"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	tuiperm "github.com/daniilperestoronin/ulmi/internal/tui/perm"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuisess "github.com/daniilperestoronin/ulmi/internal/tui/sess"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

// WithPermissionsConfig stores the base permissions config and per-agent tool
// overrides used when rebuilding the evaluator on agent/mode switches.
// It syncs the status bar mode/preset. Runtime mode cycles use setSessionMode.
func WithPermissionsConfig(perms config.PermissionsConfig, agentTools map[string]string) Option {
	return func(a *App) {
		a.perm.Configure(perms, agentTools)
		refreshToolsForMode(*a)
		rebuildPermEval(*a)
		*a = syncStatusMode(*a)
	}
}

// WithAgentToolPermsLookup registers a callback that resolves agents.<name>.tools
// when switching agent profiles.
func WithAgentToolPermsLookup(fn func(string) map[string]string) Option {
	return func(a *App) { a.perm.LookupAgentTools = fn }
}

var applyPermissions = func(a App, cfg config.PermissionsConfig, preset permission.Preset) App {
	a.perm.ApplyConfig(cfg, preset)
	rebuildPermEval(a)
	return syncStatusMode(a)
}

var rebuildPermEval = func(a App) {
	a.perm.RebuildEval(a.deps.agentDef.PermPolicy, tuiperm.MCPConfigs(a.deps.mcpManager))
}

// WithSessionGrants attaches a shared grant store (e.g. with the sub-agent runtime).
func WithSessionGrants(g *permission.SessionGrants) Option {
	return func(a *App) {
		if g == nil {
			g = permission.NewSessionGrants()
		}
		a.perm.Grants = g
		if a.perm.Eval != nil {
			rebuildPermEval(*a)
		}
	}
}

var refreshToolsForMode = func(a App) {
	a.deps.tools = a.perm.ToolsForMode(a.deps.agentDef, a.deps.allTools)
}

var syncStatusMode = func(a App) App {
	a.status.Mode, a.status.PermPreset = a.perm.StatusFields()
	return a
}

var setSessionMode = func(a App, mode permission.SessionMode) App {
	a.perm.SetMode(mode)
	refreshToolsForMode(a)
	rebuildPermEval(a)
	a = applySystemPrompt(a)
	return syncStatusMode(a)
}

var handleCycleSessionMode = func(a App) tea.Model {
	a = setSessionMode(a, a.perm.CycleMode())
	a.chat.AddMessage("tool", tuiperm.CycleNotice(a.perm.Mode))
	return a
}

var handlePlanSlash = func(a App, args string) (tea.Model, tea.Cmd) {
	a = setSessionMode(a, permission.ModePlan)
	args = strings.TrimSpace(args)
	if args == "" {
		a.chat.AddMessage("tool", tuiperm.PlanIdleNotice())
		return a, nil
	}
	return deliverUserPrompt(a, "/plan "+args, args)
}

var handleAskSlash = func(a App, args string) (tea.Model, tea.Cmd) {
	a = setSessionMode(a, permission.ModeAsk)
	args = strings.TrimSpace(args)
	if args == "" {
		a.chat.AddMessage("tool", tuiperm.AskIdleNotice())
		return a, nil
	}
	return deliverUserPrompt(a, "/ask "+args, args)
}

var handleBuildSlash = func(a App) tea.Model {
	a = setSessionMode(a, permission.ModeBuild)
	a.chat.AddMessage("tool", tuiperm.BuildNotice())
	return a
}

var handlePermissionsChanged = func(a App, msg tuiops.PermissionsChangedMsg) tea.Model {
	return applyPermissions(a, msg.Config, permission.ParsePreset(msg.Preset))
}

var handlePermissionsClosed = func(a App, msg tuiops.PermissionsClosedMsg) tea.Model {
	a = applyPermissions(a, msg.Config, permission.ParsePreset(msg.Preset))
	a.overlay.ClosePermissions()
	return a
}

var handlePermissionsPersist = func(a App, msg tuiops.PermissionsPersistMsg) tea.Model {
	a = applyPermissions(a, msg.Config, permission.ParsePreset(msg.Preset))
	notice, status := tuiperm.PersistNotice(config.SavePermissions(msg.Config))
	a.chat.AddMessage("tool", notice)
	a.overlay.PermissionsView.SetStatus(status)
	return a
}

var handleAgentSelected = func(a App, agentName string) tea.Model {
	a.overlay.CloseAgents()
	pick := proj.SelectAgent(a.deps.agentReg, a.deps.agentDef.Name, agentName)
	if !pick.OK {
		a.chat.AddMessage("tool", proj.UnknownAgent(agentName))
		return a
	}
	if !pick.Same {
		a = applyAgentModel(a, pick.Def)
		a.deps.agentDef = pick.Def
		a.status.Agent = pick.Def.Name
		if a.perm.LookupAgentTools != nil {
			a.perm.AgentTools = a.perm.LookupAgentTools(pick.Def.Name)
		}
	}
	a, modeSynced := applyBuiltinSessionMode(a, pick.Def.Name)
	if !pick.Same && !modeSynced {
		refreshToolsForMode(a)
		rebuildPermEval(a)
		a = applySystemPrompt(a)
		a = syncStatusMode(a)
	}
	if pick.Same {
		return a
	}
	a.chat.AddMessage("tool", proj.AgentSwitched(pick.Def.Name, string(pick.Def.Mode)))
	return a
}

var applyAgentModel = func(a App, def agent.Def) App {
	pick, ok := proj.AgentModelFor(a.deps.registry, def)
	if !ok {
		return a
	}
	a.deps.model = pick.Model
	a.deps.provider = pick.Provider
	if pick.Group != "" {
		a.deps.activeGroup = pick.Group
	}
	a.status.Model = pick.Status
	return a
}

var applyBuiltinSessionMode = func(a App, name string) (App, bool) {
	mode, ok := builtinSessionMode(name)
	if !ok || a.perm.Mode == mode {
		return a, false
	}
	return setSessionMode(a, mode), true
}

var handleSkillSelected = func(a App, name string) tea.Model {
	a.overlay.CloseSkills()
	a.input.InsertDollarSkill(name)
	return a
}

var handleSkillToggle = func(a App, name string) tea.Model {
	notice, refresh, changed := tuioverlay.ToggleSkill(a.deps.skillCatalog, name)
	if !changed {
		return a
	}
	if refresh {
		a = applySystemPrompt(a)
	}
	a.chat.AddMessage("tool", notice)
	a.overlay.ReplaceSkillsIfOpen(a.deps.skillCatalog, a.width, a.height)
	return a
}

var activateSkillMentions = func(a App, text string) App {
	notices, refresh := tuioverlay.MentionSkills(a.deps.skillCatalog, text)
	tuichrome.AddToolNotices(&a.chat, notices)
	if refresh {
		return applySystemPrompt(a)
	}
	return a
}

var applySystemPrompt = func(a App) App {
	base := agent.BuildSystemPromptForWorkspace(a.deps.agentDef, a.deps.tools, a.status.Dir)
	a.sess.ApplySystem(base, tuisess.DynamicSystem(a.perm.Mode, a.sess.Goal, tuioverlay.SkillBlock(a.deps.skillCatalog)))
	return refreshContextUsed(a)
}

// SyncSystemPrompt rebuilds leading system messages from agent, mode, goal, and skills.
var SyncSystemPrompt = func(a App) App {
	return applySystemPrompt(a)
}

var onToolFileAccess = func(a App, calls []llm.ToolCall) App {
	notices, refresh := tuioverlay.AutoSkills(a.deps.skillCatalog, calls)
	tuichrome.AddToolNotices(&a.chat, notices)
	if refresh {
		return applySystemPrompt(a)
	}
	return a
}

var handleGoalSlash = func(a App, args string) App {
	goal, notice, refresh := tuisess.GoalSlash(a.sess.Goal, args)
	a.sess.Goal = goal
	if refresh {
		a = applySystemPrompt(a)
	}
	a.chat.AddMessage("tool", notice)
	return a
}

func (a App) applyPermOutcome(out PermOutcome) (App, tea.Cmd) {
	for _, n := range out.Notices {
		a.chat.AddMessage("tool", n)
	}
	if out.StartExecute {
		for _, label := range proj.BuildToolInvokeLabels(out.Approved) {
			a.chat.AddMessage("tool", label)
		}
	}
	if out.Show != nil {
		a.overlay.OpenConfirm(confirmView(a, *out.Show))
	}
	if out.Replace != nil {
		a.overlay.ReplaceConfirm(confirmView(a, *out.Replace))
	}
	if out.CloseConfirm {
		a.overlay.CloseConfirm()
	}
	if out.Relayout {
		a = a.relayout()
	}
	var cmd tea.Cmd
	if out.StartExecute {
		var execCmd tea.Cmd
		a, execCmd = startToolExecute(a, out.Approved, out.Results)
		cmd = execCmd
	}
	if out.ListenAsk {
		cmd = tea.Batch(cmd, ensureAskListen(a))
	}
	return a, cmd
}

var confirmView = func(a App, c PermConfirm) strip.ConfirmModel {
	if c.Agent != "" {
		return newConfirmViewForAgent(a, c.Agent, c.ToolName, c.Subject, c.Queue)
	}
	return newConfirmView(a, c.ToolName, c.Subject, c.Queue)
}

var evaluatePermission = func(a App, call llm.ToolCall) (permission.Level, string) {
	return a.perm.Evaluate(call)
}

var permEval = func(a App) func(llm.ToolCall) (permission.Level, string) {
	return func(call llm.ToolCall) (permission.Level, string) {
		return evaluatePermission(a, call)
	}
}

var showToolConfirm = func(a App, state *pendingConfirmState) App {
	a, _ = a.applyPermOutcome(a.perm.BeginConfirm(state))
	return a
}

var handleConfirmApproved = func(a App, msg strip.ConfirmApprovedMsg) (tea.Model, tea.Cmd) {
	toolName, subject := a.perm.CurrentSubject()
	a, cmd := a.applyPermOutcome(a.perm.ApplyDecision(tuiperm.DecisionInput{
		Decision:    msg.Decision,
		ToolName:    toolName,
		Subject:     subject,
		Pattern:     a.overlay.ConfirmView.Pattern(),
		AgentPolicy: a.deps.agentDef.PermPolicy,
		MCP:         tuiperm.MCPConfigs(a.deps.mcpManager),
	}))
	if a.perm.PendingSubAsk != nil {
		a = replyPendingSubAsk(a, true)
		a.overlay.CloseConfirm()
		a = a.relayout()
		return a, tea.Batch(cmd, ensureAskListen(a))
	}
	a, advCmd := a.applyPermOutcome(a.perm.ApproveCurrent())
	return a, tea.Batch(cmd, advCmd)
}

var newConfirmView = func(a App, toolName, subject string, queue int) strip.ConfirmModel {
	return tuiperm.NewConfirm(toolName, subject, queue, a.width)
}

var newConfirmViewForAgent = func(a App, agent, toolName, subject string, queue int) strip.ConfirmModel {
	return tuiperm.NewConfirmForAgent(agent, toolName, subject, queue, a.width)
}

var handleConfirmDenied = func(a App) (tea.Model, tea.Cmd) {
	if a.perm.PendingSubAsk != nil {
		a = replyPendingSubAsk(a, false)
	}
	return a.applyPermOutcome(a.perm.DenyCurrent())
}

// WithQuestionBridge attaches the question-tool bridge.
func WithQuestionBridge(b *permission.QuestionBridge) Option {
	return func(a *App) { a.perm.QuestionBridge = b }
}

var ensureQuestionListen = func(a App) tea.Cmd {
	if a.perm.QuestionBridge == nil {
		return nil
	}
	return tuiperm.QuestionListenCmd(a.perm.QuestionBridge.Requests())
}

var applyQuestion = func(a App, msg questionMsg) App {
	a.perm.PendingQuestion = &msg.Req
	a.overlay.OpenQuestionFrom(proj.QuestionItemsFrom(msg.Req.Questions), msg.Req.Agent, a.width)
	a = a.relayout()
	return a
}

var replyPendingQuestion = func(a App, reply permission.QuestionReply) App {
	if a.perm.PendingQuestion == nil {
		return a
	}
	a.perm.PendingQuestion.Reply(reply)
	a.perm.PendingQuestion = nil
	a.overlay.CloseQuestion()
	a.chat.ClearInlineConfirm()
	return a
}
