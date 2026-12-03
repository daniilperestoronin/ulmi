package ops

import (
	tea "charm.land/bubbletea/v2"
)

// MCPClosedMsg is emitted when the MCP overlay is dismissed.
type MCPClosedMsg struct{}

// MCPReconnectMsg requests a reconnect for the named server.
type MCPReconnectMsg struct{ Server string }

// MCPDisableMsg requests disabling the named server.
type MCPDisableMsg struct{ Server string }

// MCPEnableMsg requests enabling the named server.
type MCPEnableMsg struct{ Server string }

// MCPToolToggleMsg requests toggling a specific tool on a server.
type MCPToolToggleMsg struct {
	Server string
	Tool   string
}

// mcpViewMode tracks whether we're showing the server list or server detail.
type mcpViewMode int

const (
	mcpModeList mcpViewMode = iota
	mcpModeDetail
)

// MCPModel is a full-screen overlay for managing MCP server connections.
// It supports a two-level navigation: server list → server detail with tools.
type MCPModel struct {
	states []MCPServerItem
	cursor int
	mode   mcpViewMode
	// toolCursor is used in detail mode for navigating tools.
	toolCursor int
	width      int
	height     int
	// disabledTools tracks which tools are disabled per server.
	// Key: "server:tool" → true means disabled.
	disabledTools map[string]bool
}

// NewMCPModel creates the MCP overlay populated with current server states.
func NewMCPModel(states []MCPServerItem) MCPModel {
	return MCPModel{
		states:        states,
		mode:          mcpModeList,
		disabledTools: make(map[string]bool),
	}
}

// NewMCPModelWithDisabled creates the overlay with pre-populated disabled-tools set.
func NewMCPModelWithDisabled(states []MCPServerItem, disabled map[string]bool) MCPModel {
	d := make(map[string]bool, len(disabled))
	for k, v := range disabled {
		d[k] = v
	}
	return MCPModel{
		states:        states,
		mode:          mcpModeList,
		disabledTools: d,
	}
}

// SetSize updates the overlay dimensions.
func (m *MCPModel) SetSize(w, h int) {
	m.width = w
	m.height = h
}

// DisabledTools returns the current disabled-tools map for state preservation.
func (m MCPModel) DisabledTools() map[string]bool {
	return m.disabledTools
}

// Init satisfies tea.Model.
func (m MCPModel) Init() tea.Cmd { return nil }

// Update handles navigation and actions.
func (m MCPModel) Update(msg tea.Msg) (MCPModel, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}

	switch m.mode {
	case mcpModeList:
		return m.updateList(kp)
	case mcpModeDetail:
		return m.updateDetail(kp)
	}
	return m, nil
}
func (m MCPModel) updateList(kp tea.KeyPressMsg) (MCPModel, tea.Cmd) {
	switch kp.String() {
	case "esc", "q", "ctrl+c":
		return m, func() tea.Msg { return MCPClosedMsg{} }
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.states)-1 {
			m.cursor++
		}
	case "enter", "l":
		if len(m.states) > 0 {
			m.mode = mcpModeDetail
			m.toolCursor = 0
		}
	case "r":
		if len(m.states) > 0 {
			name := m.states[m.cursor].Name
			return m, func() tea.Msg { return MCPReconnectMsg{Server: name} }
		}
	case "d":
		if len(m.states) > 0 {
			s := m.states[m.cursor]
			if s.Status == MCPDisabled {
				return m, func() tea.Msg { return MCPEnableMsg{Server: s.Name} }
			}
			return m, func() tea.Msg { return MCPDisableMsg{Server: s.Name} }
		}
	}
	return m, nil
}
func (m MCPModel) updateDetail(kp tea.KeyPressMsg) (MCPModel, tea.Cmd) {
	switch kp.String() {
	case "esc", "q", "h":
		m.mode = mcpModeList
		return m, nil
	case "up", "k":
		if m.toolCursor > 0 {
			m.toolCursor--
		}
	case "down", "j":
		s := m.selectedState()
		if s != nil && m.toolCursor < len(s.Tools)-1 {
			m.toolCursor++
		}
	case "r":
		if s := m.selectedState(); s != nil {
			name := s.Name
			return m, func() tea.Msg { return MCPReconnectMsg{Server: name} }
		}
	case "d":
		if s := m.selectedState(); s != nil {
			if s.Status == MCPDisabled {
				return m, func() tea.Msg { return MCPEnableMsg{Server: s.Name} }
			}
			return m, func() tea.Msg { return MCPDisableMsg{Server: s.Name} }
		}
	case "space", "t":
		s := m.selectedState()
		if s != nil && m.toolCursor >= 0 && m.toolCursor < len(s.Tools) {
			toolName := s.Tools[m.toolCursor].Name
			server := s.Name
			key := server + ":" + toolName
			m.disabledTools[key] = !m.disabledTools[key]
			return m, func() tea.Msg {
				return MCPToolToggleMsg{Server: server, Tool: toolName}
			}
		}
	}
	return m, nil
}
func (m MCPModel) selectedState() *MCPServerItem {
	if m.cursor >= 0 && m.cursor < len(m.states) {
		return &m.states[m.cursor]
	}
	return nil
}
