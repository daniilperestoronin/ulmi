package proj

import (
	"github.com/daniilperestoronin/ulmi/internal/tokencounter"
	"github.com/daniilperestoronin/ulmi/internal/tui/sess"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// DetailsPanel maps session stats onto the details overlay DTO.
func DetailsPanel(model, agent string, tokens int, cost float64, st sess.Stats) list.DetailsData {
	return list.DetailsData{
		Model:            model,
		Agent:            agent,
		Tokens:           tokens,
		InputTokens:      st.InputTokens,
		OutputTokens:     st.OutputTokens,
		CacheReadTokens:  st.CacheReadTokens,
		CacheWriteTokens: st.CacheWriteTokens,
		Cost:             cost,
		ToolCalls:        st.ToolCallCount,
		LastTurnLine:     tokencounter.FormatUsageLine(st.LastTurn.Usage, st.LastTurn.Cost),
		Note:             "Cost estimated at list rates",
	}
}

// StatusPanelInput is the status-overlay gatherer payload.
type StatusPanelInput struct {
	Dir, Model, Agent, Mode, PermPreset                 string
	ContextUsed, ContextWindow                          int
	SessionTokens                                       int
	Cost                                                float64
	Stats                                               sess.Stats
	TasksRunning, MCPConnected, MCPTotal, AutoCompactAt int
	MCPServers                                          []status.MCPServerStatus
}

// StatusPanel maps session chrome onto the status overlay DTO.
func StatusPanel(in StatusPanelInput) status.StatusPanelData {
	return status.StatusPanelData{
		Dir:           in.Dir,
		Model:         in.Model,
		Agent:         in.Agent,
		Mode:          in.Mode,
		PermPreset:    in.PermPreset,
		ContextUsed:   in.ContextUsed,
		ContextWindow: in.ContextWindow,
		SessionTokens: in.SessionTokens,
		InputTokens:   in.Stats.InputTokens,
		OutputTokens:  in.Stats.OutputTokens,
		Cost:          in.Cost,
		ToolCalls:     in.Stats.ToolCallCount,
		TasksRunning:  in.TasksRunning,
		MCPConnected:  in.MCPConnected,
		MCPTotal:      in.MCPTotal,
		MCPServers:    in.MCPServers,
		AutoCompactAt: in.AutoCompactAt,
	}
}
