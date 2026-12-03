package chat

import (
	tea "charm.land/bubbletea/v2"
)

// Init satisfies tea.Model (viewport needs Init).
func (m ChatModel) Init() tea.Cmd { return nil }

// Update handles scroll keys, mouse wheel, and other viewport messages.
func (m ChatModel) Update(msg tea.Msg) (ChatModel, tea.Cmd) {
	var cmd tea.Cmd
	m.vp, cmd = m.vp.Update(msg)
	return m, cmd
}

// ScrollPercent returns how far the user has scrolled (0..1).
func (m ChatModel) ScrollPercent() float64 {
	return m.vp.ScrollPercent()
}

// AtBottom reports whether the viewport is scrolled to the latest content.
func (m ChatModel) AtBottom() bool {
	return m.vp.AtBottom()
}

// SetSpinning enables or disables the inline generating indicator.
func (m *ChatModel) SetSpinning(v bool) {
	m.spinning = v
	m.refreshContent(m.paintTheme())
	if v {
		m.vp.GotoBottom()
	}
}

// TickSpinner updates the spinner frame and re-renders while generating,
// while a tool-run progress line is visible (toolRunning), or while live
// sub-agent status rows are still running. Without a refresh the viewport
// keeps stale content — frames only appear on unrelated redraws (e.g. keypress).
func (m *ChatModel) TickSpinner(frame string) {
	m.spinnerFrame = frame
	if m.spinning || m.toolRunning || m.SubagentLiveRunning() {
		m.refreshContentFollowBottom()
	}
}
