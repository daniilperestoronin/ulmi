package cli

import (
	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/permission"
	"github.com/daniilperestoronin/ulmi/internal/session"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

// subagentSetup holds wired sub-agent dependencies for the TUI session.
type subagentSetup struct {
	runtime       *agent.Runtime
	manager       *taskmgr.Manager
	catalog       *agent.SubagentCatalog
	askBridge     *permission.AskBridge
	sessionGrants *permission.SessionGrants
}

type subagentSetupInput struct {
	Cfg           *config.Config
	Reg           *llm.Registry
	Provider      llm.Provider
	Model         string
	AllTools      *tool.Registry
	AgentReg      *agent.Registry
	SystemPrompt  string
	Workspace     string
	ParentSession string
	Store         session.Store
}

// buildSubagentSetup wires the sub-agent runtime, task manager, and task tool.
func buildSubagentSetup(in subagentSetupInput) subagentSetup {
	userAgents := in.AgentReg.All()
	catalog := agent.NewSubagentCatalog(userAgents)
	taskPolicy := agent.NewTaskPolicy(agent.TaskPermissionsFromConfig(in.Cfg))

	grants := permission.NewSessionGrants()
	rt := agent.NewRuntime(agent.RuntimeConfig{
		Provider:      in.Provider,
		Model:         in.Model,
		AllTools:      in.AllTools,
		LLMReg:        in.Reg,
		Catalog:       catalog,
		TaskPolicy:    taskPolicy,
		DefaultPrompt: in.SystemPrompt,
		Workspace:     in.Workspace,
		ParentSession: in.ParentSession,
		Cfg:           in.Cfg,
		AskBridge:     permission.NewAskBridge(),
		SessionGrants: grants,
	})

	mgr := taskmgr.New(rt.TaskManagerRunner())
	if st := session.AsSubtaskStore(in.Store); st != nil {
		mgr.SetSubtaskStore(st)
	}
	if in.Cfg != nil {
		mgr.SetTokenBudget(in.Cfg.AgentsTokenBudget())
		mgr.SetMaxThreads(in.Cfg.AgentsMaxThreads())
	}
	rt.SetTaskManager(mgr)

	in.AllTools.Register(agent.NewTaskTool(rt))
	in.AllTools.Register(agent.NewTaskSteerTool(mgr))
	in.AllTools.Register(agent.NewTaskCancelTool(mgr))

	return subagentSetup{
		runtime:       rt,
		manager:       mgr,
		catalog:       catalog,
		askBridge:     rt.AskBridge(),
		sessionGrants: grants,
	}
}
