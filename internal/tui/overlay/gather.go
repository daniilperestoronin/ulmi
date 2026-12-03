package overlay

import (
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/diff"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/shellsessions"
	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/taskmgr"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

// ModelsFrom builds the model picker from a registry (nil-safe).
func ModelsFrom(reg *llm.Registry, current string, w, h int) Outcome {
	var models []llm.ModelInfo
	var groups []llm.Group
	if reg != nil {
		models = reg.Models()
		groups = reg.Groups()
	}
	return OpenModels(models, groups, current, w, h)
}

// AgentsFrom builds the session agent picker from a registry (nil uses builtins).
func AgentsFrom(reg *agent.Registry, defName, mode string, w, h int) Outcome {
	defs := agent.All()
	if reg != nil {
		defs = reg.All()
	}
	return OpenAgentsForSession(proj.AgentItemsFrom(defs), defName, mode, w, h)
}

// SkillsFrom builds the skill picker from a catalog (nil-safe).
func SkillsFrom(cat *skill.Catalog, w, h int) Outcome {
	var all, active []skill.Skill
	if cat != nil {
		all = cat.All()
		active = cat.Activated()
	}
	return OpenSkills(all, active, w, h)
}

// MCPFrom builds the MCP overlay, or a notice when no manager is configured.
func MCPFrom(items []ops.MCPServerItem, disabled map[string]bool, configured bool, w, h int) Outcome {
	if !configured {
		return Outcome{Notice: "⚠  No MCP servers configured."}
	}
	return OpenMCP(items, disabled, w, h)
}

// MCPFromManager builds the MCP overlay from a live manager (nil-safe).
func MCPFromManager(mgr *mcp.Manager, w, h int) Outcome {
	if mgr == nil {
		return MCPFrom(nil, nil, false, w, h)
	}
	states := mgr.States()
	return MCPFrom(proj.MCPServerItemsFrom(states), proj.DisabledMCPTools(mgr.Configs(), states), true, w, h)
}

// TasksFrom builds the current-session task list window.
func TasksFrom(jobs []taskmgr.Job, w, h int) Outcome {
	return OpenTasks(proj.TaskItemsFromJobs(jobs), w, h)
}

// PsFrom builds the process-list window from live shell sessions.
func PsFrom(sessions []shellsessions.Session, w, h int) Outcome {
	return OpenPs(proj.ShellItemsFrom(sessions), w, h)
}

// DiffFrom builds the workspace diff viewer.
func DiffFrom(data diff.ViewerData, dir string, w, h int, refresh tea.Cmd) Outcome {
	return OpenDiff(data, dir, w, h, refresh)
}

// EditorFrom builds the full-screen editor, or a zero outcome while streaming.
func EditorFrom(streaming bool, seed string, w, h int) Outcome {
	if streaming {
		return Outcome{}
	}
	return OpenEditor(seed, w, h)
}

// StatusFrom toggles the status panel from a gatherer payload.
func StatusFrom(showing bool, in proj.StatusPanelInput, width int) Outcome {
	return ToggleStatus(showing, proj.StatusPanel(in), width)
}

// SkillBlock is the skill catalog prompt trailer (nil-safe).
func SkillBlock(cat *skill.Catalog) string {
	if cat == nil {
		return ""
	}
	return cat.PromptBlock()
}
