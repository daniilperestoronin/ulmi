package status

import (
	"fmt"
	"strconv"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tokencounter"
)

// StatusPanelClosedMsg is emitted when the status panel is dismissed.
//
//nolint:revive // 9.5 widget name.
type StatusPanelClosedMsg struct{}

// MCPServerStatus is one MCP server row in the status panel.
type MCPServerStatus struct {
	Name   string
	Status string
}

// StatusPanelData contains the extended session status for the overlay.
//
//nolint:revive // 9.5 widget name.
type StatusPanelData struct {
	Dir           string
	Model         string
	Agent         string
	Mode          string
	PermPreset    string
	ContextUsed   int
	ContextWindow int
	SessionTokens int
	InputTokens   int
	OutputTokens  int
	Cost          float64
	ToolCalls     int
	TasksRunning  int
	MCPConnected  int
	MCPTotal      int
	MCPServers    []MCPServerStatus
	AutoCompactAt int
}

// StatusPanelModel renders the extended status overlay.
//
//nolint:revive // 9.5 widget name.
type StatusPanelModel struct {
	data  StatusPanelData
	width int
}

// NewStatusPanelModel creates a StatusPanelModel with the given data.
func NewStatusPanelModel(data StatusPanelData) StatusPanelModel {
	return StatusPanelModel{data: data}
}

// SetSize updates the render width.
func (m *StatusPanelModel) SetSize(w int) { m.width = w }

// Init satisfies tea.Model.
func (m StatusPanelModel) Init() tea.Cmd { return nil }

// Update handles keyboard events. Esc or q dismisses the panel.
func (m StatusPanelModel) Update(msg tea.Msg) (StatusPanelModel, tea.Cmd) {
	if kp, ok := msg.(tea.KeyPressMsg); ok {
		switch kp.String() {
		case "esc", "q":
			return m, func() tea.Msg { return StatusPanelClosedMsg{} }
		}
	}
	return m, nil
}

// View renders the status panel as a bordered box.
func (m StatusPanelModel) View(th theme.Theme) string {
	d := m.data
	r := newDetailRows(th)
	r.line(detailsTitleStyle(th).Render("  Session Status"))
	r.line("")
	writeStatusIdentity(r, d)
	writeStatusContext(r, d)
	writeStatusUsage(r, d)
	writeStatusMCP(r, d)
	r.line("")
	r.line(r.ls.Render("  esc / q  close"))
	return r.render(m.width)
}

func writeStatusIdentity(r *detailRows, d StatusPanelData) {
	if d.Dir != "" {
		r.line(r.row("Directory", d.Dir, false))
	}
	r.line(r.row("Model", d.Model, true))
	r.line(r.row("Agent", d.Agent, false))
	mode := d.Mode
	if mode == "" || mode == "agent" {
		mode = "build"
	}
	r.line(r.row("Mode", mode, mode != "build"))
	preset := d.PermPreset
	if preset == "" {
		preset = "manual"
	}
	r.line(r.row("Permissions", preset, preset != "manual"))
}

func writeStatusContext(r *detailRows, d StatusPanelData) {
	r.line("")
	r.line(helpSectionStyle(r.th).Render("  Context"))
	switch {
	case d.ContextWindow > 0 && d.ContextUsed > 0:
		pct := int(float64(d.ContextUsed) / float64(d.ContextWindow) * 100)
		if pct > 100 {
			pct = 100
		}
		r.line(r.row("Fill", fmt.Sprintf("%s / %s (%d%%)",
			formatTokens(d.ContextUsed), formatTokens(d.ContextWindow), pct), true))
		r.line("  " + renderContextBar(r.th, pct, 28))
	case d.SessionTokens > 0:
		r.line(r.row("Session tokens", formatTokens(d.SessionTokens), true))
	default:
		r.line(r.row("Context", "no usage yet", false))
	}
	if d.AutoCompactAt > 0 {
		r.line(r.row("Auto-compact", formatTokens(d.AutoCompactAt), false))
	}
}

func writeStatusUsage(r *detailRows, d StatusPanelData) {
	r.line("")
	r.line(helpSectionStyle(r.th).Render("  Usage"))
	r.line(r.row("Input tokens", strconv.Itoa(d.InputTokens), false))
	r.line(r.row("Output tokens", strconv.Itoa(d.OutputTokens), false))
	if cost := tokencounter.FormatCost(d.Cost); cost != "" {
		r.line(r.row("Cost", cost, false))
	}
	r.line(r.row("Tool calls", strconv.Itoa(d.ToolCalls), false))
	if d.TasksRunning > 0 {
		r.line(r.row("Tasks running", strconv.Itoa(d.TasksRunning), false))
	}
}

func writeStatusMCP(r *detailRows, d StatusPanelData) {
	r.line("")
	r.line(helpSectionStyle(r.th).Render("  MCP"))
	if d.MCPTotal == 0 {
		r.line(r.row("Servers", "none configured", false))
		return
	}
	r.line(r.row("Connected", fmt.Sprintf("%d / %d", d.MCPConnected, d.MCPTotal), true))
	for _, s := range d.MCPServers {
		r.line(r.row("  "+s.Name, s.Status, s.Status == "connected"))
	}
}
