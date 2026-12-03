package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/diff"
	"github.com/daniilperestoronin/ulmi/internal/theme"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuistatus "github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// applyOverlayOutcome is the named chrome-apply point for overlay.Outcome.
// Overlay policy never takes App.
func (a App) applyOverlayOutcome(out OverlayOutcome) (App, tea.Cmd) {
	a.overlay.Apply(out)
	if out.Notice != "" {
		a.chat.AddMessage("tool", out.Notice)
	}
	if out.ReplaceDollar != "" {
		a.input.ReplaceDollarQuery(out.ReplaceDollar)
	}
	if out.ReplaceAt != "" {
		a.input.ReplaceAtQuery(out.ReplaceAt)
	}
	if out.ReplaceEditorAt != "" {
		a.overlay.EditorOverlay.ReplaceAtQuery(out.ReplaceEditorAt)
	}
	if out.ResetInput {
		a.input.Reset()
	}
	if out.Relayout {
		a = a.relayout()
	}
	return a, out.Cmd
}

// handleExit exits the application. When a generation is in progress it
// enters an "exit confirmation" state and waits for y/n.
var handleExit = func(a App) (tea.Model, tea.Cmd) {
	if a.turn.Stream.Streaming {
		a.overlay.OpenExitConfirm()
		return a, nil
	}
	return quit(a)
}

func asApp(m tea.Model, c tea.Cmd) (App, tea.Cmd) {
	a, _ := m.(App)
	return a, c
}

// overlayCmds is the overlay routing table. Entries are function literals
// (not package func declarations) so App chrome stays in applyOverlayOutcome
// without a named coordinator per window.
var overlayCmds = struct {
	Help, Details, Status, Context, Themes, Editor, Models, Agents, MCP, Skills, Diff, Tasks, Ps, Permissions func(App) (tea.Model, tea.Cmd)
}{
	Help: func(a App) (tea.Model, tea.Cmd) {
		return a.applyOverlayOutcome(tuioverlay.OpenHelp(tuioverlay.HelpInput{Leader: a.km.Leader(), Commands: slashRegistry(a).All(), Width: a.width, Height: a.height}))
	},
	Details: func(a App) (tea.Model, tea.Cmd) {
		d := proj.DetailsPanel(a.deps.model, a.deps.agentDef.Name, a.status.Tokens, a.status.Cost, a.sess.Stats)
		return a.applyOverlayOutcome(tuioverlay.ToggleDetails(a.overlay.Showing(tuioverlay.Details), d, a.width))
	},
	Status: func(a App) (tea.Model, tea.Cmd) {
		in := proj.StatusPanelInput{
			Dir: a.status.Dir, Model: a.deps.model, Agent: a.deps.agentDef.Name,
			Mode: string(a.perm.Mode), PermPreset: string(a.perm.Preset),
			ContextUsed: buildContextData(a).EstimatedTotal, ContextWindow: a.sess.ModelInfo.ContextWindow,
			SessionTokens: a.status.Tokens, Cost: a.status.Cost, Stats: a.sess.Stats,
			TasksRunning: a.status.SubagentsRunning, MCPConnected: a.status.MCPConnected,
			MCPTotal: a.status.MCPTotal, MCPServers: mcpServerStatuses(a), AutoCompactAt: a.sess.AutoCompactTokens,
		}
		return a.applyOverlayOutcome(tuioverlay.StatusFrom(a.overlay.Showing(tuioverlay.Status), in, a.width))
	},
	Context: func(a App) (tea.Model, tea.Cmd) {
		return a.applyOverlayOutcome(tuioverlay.ToggleContext(a.overlay.Showing(tuioverlay.Context), buildContextData(a), a.width))
	},
	Themes: func(a App) (tea.Model, tea.Cmd) {
		themes := a.deps.themes
		if len(themes) == 0 {
			themes = theme.All()
		}
		return a.applyOverlayOutcome(tuioverlay.OpenThemes(themes, a.Theme().Name, a.width, a.height))
	},
	Editor: func(a App) (tea.Model, tea.Cmd) {
		return a.applyOverlayOutcome(tuioverlay.EditorFrom(a.turn.Stream.Streaming, a.input.Value(), a.width, a.height))
	},
	Models: func(a App) (tea.Model, tea.Cmd) {
		return a.applyOverlayOutcome(tuioverlay.ModelsFrom(a.deps.registry, a.deps.model, a.width, a.height))
	},
	Agents: func(a App) (tea.Model, tea.Cmd) {
		return a.applyOverlayOutcome(tuioverlay.AgentsFrom(a.deps.agentReg, a.deps.agentDef.Name, string(a.perm.Mode), a.width, a.height))
	},
	MCP: func(a App) (tea.Model, tea.Cmd) {
		return a.applyOverlayOutcome(tuioverlay.MCPFromManager(a.deps.mcpManager, a.width, a.height))
	},
	Skills: func(a App) (tea.Model, tea.Cmd) {
		return a.applyOverlayOutcome(tuioverlay.SkillsFrom(a.deps.skillCatalog, a.width, a.height))
	},
	Diff: func(a App) (tea.Model, tea.Cmd) {
		a = ensureSnapshotManager(a)
		return a.applyOverlayOutcome(tuioverlay.DiffFrom(
			appDiffViewerData(a), a.status.Dir, a.width, a.height, tuioverlay.DiffRefreshCmd()))
	},
	Tasks: func(a App) (tea.Model, tea.Cmd) {
		a.chrome.TasksGlobal = false
		return a.applyOverlayOutcome(tuioverlay.TasksFrom(proj.LiveJobs(a.deps.taskMgr), a.width, a.height))
	},
	Ps: func(a App) (tea.Model, tea.Cmd) {
		return a.applyOverlayOutcome(tuioverlay.PsFrom(a.bash.Sessions(), a.width, a.height))
	},
	Permissions: func(a App) (tea.Model, tea.Cmd) {
		cfg, preset := a.perm.OverlayConfig()
		return a.applyOverlayOutcome(tuioverlay.OpenPermissions(newPermissionsOverlay(cfg, preset), a.width, a.height))
	},
}

var appDiffViewerData = func(a App) diff.ViewerData {
	return proj.BuildDiffViewerData(a.Context(), a.status.Dir, a.sess.History, a.deps.snapshotMgr)
}

var handleDiffSourceChanged = func(a App, sourceIndex int) tea.Model {
	data, ok := tuioverlay.ApplyDiffSource(a.overlay.DiffView.Data(), sourceIndex, nil)
	if !ok {
		return a
	}
	data.Files = proj.FilesForDiffSource(a.Context(), data.Sources[sourceIndex], a.sess.History, a.deps.snapshotMgr, a.status.Dir)
	a.overlay.ReplaceDiff(a.overlay.DiffView.WithData(data))
	return a
}

var handleDiffRefresh = func(a App) (tea.Model, tea.Cmd) {
	if !a.overlay.Showing(tuioverlay.Diff) {
		return a, nil
	}
	cur := a.overlay.DiffView.Data()
	fresh := appDiffViewerData(a)
	data := proj.PreserveDiffSelection(cur, fresh, func(i int) []diff.FileChange {
		return proj.FilesForDiffSource(a.Context(), fresh.Sources[i], a.sess.History, a.deps.snapshotMgr, a.status.Dir)
	})
	a.overlay.ReplaceDiff(a.overlay.DiffView.SetDataPreserveNav(data))
	return a, tuioverlay.DiffRefreshCmd()
}

var mcpServerStatuses = func(a App) []tuistatus.MCPServerStatus {
	return proj.MCPStatusesFrom(a.deps.mcpManager)
}

var handleMCPReconnect = func(a App, server string) (tea.Model, tea.Cmd) {
	mgr := a.deps.mcpManager
	if mgr == nil {
		return a, nil
	}
	return a, func() tea.Msg {
		return mcpActionDoneMsg{Server: server, Action: "reconnect", Err: mgr.Reconnect(a.Context(), server)}
	}
}

var handleMCPDisable = func(a App, server string) (tea.Model, tea.Cmd) {
	mgr := a.deps.mcpManager
	if mgr == nil {
		return a, nil
	}
	return a, func() tea.Msg {
		return mcpActionDoneMsg{Server: server, Action: "disable", Err: mgr.Disable(a.Context(), server)}
	}
}

var handleMCPEnable = func(a App, server string) (tea.Model, tea.Cmd) {
	mgr := a.deps.mcpManager
	if mgr == nil {
		return a, nil
	}
	return a, func() tea.Msg {
		return mcpActionDoneMsg{Server: server, Action: "enable", Err: mgr.Enable(a.Context(), server)}
	}
}

var handleMCPActionDone = func(a App, msg mcpActionDoneMsg) tea.Model {
	a.chat.AddMessage("tool", proj.MCPActionNotice(msg.Action, msg.Server, msg.Err))
	a.overlay.RefreshMCPFrom(a.deps.mcpManager, a.width, a.height)
	return updateMCPStatus(a)
}

var handleMCPToolToggle = func(a App, server, toolName string) tea.Model {
	if a.deps.mcpManager == nil {
		return a
	}
	enabled, err := a.deps.mcpManager.ToggleTool(withLogIdentity(a.Context(), a), server, toolName)
	a.chat.AddMessage("tool", proj.MCPToggleNotice(server, toolName, enabled, err))
	return a
}

var updateMCPStatus = func(a App) App {
	a.status.MCPTotal, a.status.MCPConnected = proj.MCPCounts(a.deps.mcpManager)
	return a
}
