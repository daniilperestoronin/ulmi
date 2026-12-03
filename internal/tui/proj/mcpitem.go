package proj

import (
	"github.com/daniilperestoronin/ulmi/internal/mcp"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
)

// MCPServerItemFrom maps engine data to a widget DTO.
func MCPServerItemFrom(s mcp.ServerState) ops.MCPServerItem {
	item := ops.MCPServerItem{
		Name:          s.Name,
		Status:        string(s.Status),
		ConnectedAt:   s.ConnectedAt,
		ResourceCount: len(s.Resources),
		PromptCount:   len(s.Prompts),
	}
	if s.Error != nil {
		item.Error = s.Error.Error()
	}
	if len(s.Tools) > 0 {
		item.Tools = make([]ops.MCPToolItem, len(s.Tools))
		for i, t := range s.Tools {
			item.Tools[i] = ops.MCPToolItem{Name: t.Name, Description: t.Description}
		}
	}
	return item
}

// MCPServerItemsFrom maps engine data to a widget DTO.
func MCPServerItemsFrom(states []mcp.ServerState) []ops.MCPServerItem {
	if len(states) == 0 {
		return nil
	}
	out := make([]ops.MCPServerItem, len(states))
	for i, s := range states {
		out[i] = MCPServerItemFrom(s)
	}
	return out
}
