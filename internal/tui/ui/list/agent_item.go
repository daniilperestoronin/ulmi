// Package list is catalog pickers, help, and session-details overlays.
package list

// AgentItem is the views projection of an agent profile for the picker.
// It does not include engine config (system prompt, permission policy).
type AgentItem struct {
	Name         string
	Description  string
	Mode         string
	AllowedTools []string
}
