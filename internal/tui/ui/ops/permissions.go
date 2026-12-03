package ops

import (
	"fmt"
	"maps"
	"sort"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

// PermissionsClosedMsg is emitted when the permissions overlay is dismissed.
// Config/Preset carry the final session policy to apply.
type PermissionsClosedMsg struct {
	Config config.PermissionsConfig
	Preset string
}

// PermissionsChangedMsg is emitted when the session policy was mutated (overlay stays open).
type PermissionsChangedMsg struct {
	Config config.PermissionsConfig
	Preset string
}

// PermissionsPersistMsg requests writing the current policy to global config.
type PermissionsPersistMsg struct {
	Config config.PermissionsConfig
	Preset string
}

// PermissionsModel is an overlay for editing permission preset, per-tool
// levels, category defaults, and rules.
type PermissionsModel struct {
	cfg       config.PermissionsConfig
	preset    string
	toolNames []string // stable ordered list of tools shown in the overlay
	cursor    int
	width     int
	height    int
	status    string // transient status line
}

const (
	permRowPreset = iota
	permRowEdit
	permRowBash
	permRowFirstTool // tools start here; rules, Persist, Done follow
)

// NewPermissionsModel creates the overlay from the current effective policy.
// toolNames is the ordered tool catalog (typically built-ins plus extras);
// App prefills cfg.Tools with engine effective levels before construction.
func NewPermissionsModel(cfg config.PermissionsConfig, preset string, toolNames []string) PermissionsModel {
	if preset == "" {
		preset = parsePermPreset(cfg.Preset)
	}
	cloned := clonePerms(cfg)
	tools := toolRowNames(cloned, toolNames)
	ensureToolsMap(&cloned, tools)
	return PermissionsModel{cfg: cloned, preset: preset, toolNames: tools}
}

// SetSize updates overlay dimensions.
func (m *PermissionsModel) SetSize(w, h int) {
	m.width = w
	m.height = h
}

// SetStatus sets a transient status line.
func (m *PermissionsModel) SetStatus(s string) {
	m.status = s
}

// Init satisfies tea.Model.
func (m PermissionsModel) Init() tea.Cmd { return nil }

func (m PermissionsModel) toolsEnd() int {
	return permRowFirstTool + len(m.toolNames)
}

func (m PermissionsModel) rulesStart() int {
	return m.toolsEnd()
}

func (m PermissionsModel) persistRow() int {
	return m.rulesStart() + len(m.cfg.Rules)
}

func (m PermissionsModel) doneRow() int {
	return m.persistRow() + 1
}

func (m PermissionsModel) rowCount() int {
	// preset, edit, bash, N tools, M rules, persist, done
	return m.doneRow() + 1
}

// Update handles navigation and edits.
func (m PermissionsModel) Update(msg tea.Msg) (PermissionsModel, tea.Cmd) {
	kp, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}

	switch kp.String() {
	case "esc", "q":
		return m, m.emitClosed()
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < m.rowCount()-1 {
			m.cursor++
		}
	case "left", "h":
		m = m.cycle(-1)
		return m, m.emitChanged()
	case "right", "l", " ":
		m = m.cycle(1)
		return m, m.emitChanged()
	case "a":
		m.cfg.Rules = append(m.cfg.Rules, config.PermissionRule{
			Pattern: "**/*",
			Edit:    "ask",
			Bash:    "ask",
		})
		m.cursor = m.rulesStart() + len(m.cfg.Rules) - 1
		m.status = "added rule"
		return m, m.emitChanged()
	case "x", "d":
		ri := m.cursor - m.rulesStart()
		if ri >= 0 && ri < len(m.cfg.Rules) {
			m.cfg.Rules = append(m.cfg.Rules[:ri], m.cfg.Rules[ri+1:]...)
			if m.cursor >= m.rowCount() {
				m.cursor = m.rowCount() - 1
			}
			m.status = "removed rule"
			return m, m.emitChanged()
		}
	case "p":
		cfg := clonePerms(m.cfg)
		cfg.Preset = m.preset
		m.status = "persisting…"
		return m, func() tea.Msg {
			return PermissionsPersistMsg{Config: cfg, Preset: m.preset}
		}
	case "enter":
		if m.cursor == m.persistRow() {
			cfg := clonePerms(m.cfg)
			cfg.Preset = m.preset
			m.status = "persisting…"
			return m, func() tea.Msg {
				return PermissionsPersistMsg{Config: cfg, Preset: m.preset}
			}
		}
		if m.cursor == m.doneRow() {
			return m, m.emitClosed()
		}
		m = m.cycle(1)
		return m, m.emitChanged()
	}
	return m, nil
}

func (m PermissionsModel) emitChanged() tea.Cmd {
	cfg := clonePerms(m.cfg)
	cfg.Preset = m.preset
	return func() tea.Msg {
		return PermissionsChangedMsg{Config: cfg, Preset: m.preset}
	}
}

func (m PermissionsModel) emitClosed() tea.Cmd {
	cfg := clonePerms(m.cfg)
	cfg.Preset = m.preset
	return func() tea.Msg {
		return PermissionsClosedMsg{Config: cfg, Preset: m.preset}
	}
}

func (m PermissionsModel) cycle(dir int) PermissionsModel {
	switch {
	case m.cursor == permRowPreset:
		m.preset = cyclePermPreset(m.preset, dir)
		m.status = "preset: " + m.preset
	case m.cursor == permRowEdit:
		m.cfg.Edit = cycleLevel(m.cfg.Edit, dir)
		m.status = "edit (category): " + displayLevel(m.cfg.Edit)
	case m.cursor == permRowBash:
		m.cfg.Bash = cycleLevel(m.cfg.Bash, dir)
		m.status = "bash (category): " + displayLevel(m.cfg.Bash)
	case m.cursor >= permRowFirstTool && m.cursor < m.toolsEnd():
		ti := m.cursor - permRowFirstTool
		name := m.toolNames[ti]
		cur := displayLevel(m.cfg.Tools[name])
		next := cycleLevel(cur, dir)
		if m.cfg.Tools == nil {
			m.cfg.Tools = make(map[string]string)
		}
		m.cfg.Tools[name] = next
		m.status = name + ": " + next
	default:
		ri := m.cursor - m.rulesStart()
		if ri >= 0 && ri < len(m.cfg.Rules) {
			m.cfg.Rules[ri].Edit = cycleLevel(m.cfg.Rules[ri].Edit, dir)
			m.cfg.Rules[ri].Bash = cycleLevel(m.cfg.Rules[ri].Bash, dir)
			m.status = fmt.Sprintf("rule %q updated", m.cfg.Rules[ri].Pattern)
		}
	}
	return m
}

func parsePermPreset(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "accept_edits", "acceptedits", "accept-edits":
		return "accept_edits"
	case "dont_ask", "dontask", "dont-ask":
		return "dont_ask"
	default:
		return "manual"
	}
}

func cyclePermPreset(cur string, dir int) string {
	return cycleChoice(parsePermPreset(cur), []string{"manual", "accept_edits", "dont_ask"}, dir)
}

func cycleChoice(cur string, order []string, dir int) string {
	idx := 0
	cur = strings.ToLower(strings.TrimSpace(cur))
	for i, v := range order {
		if v == cur {
			idx = i
			break
		}
	}
	idx = (idx + dir) % len(order)
	if idx < 0 {
		idx += len(order)
	}
	return order[idx]
}

func cycleLevel(cur string, dir int) string {
	if strings.TrimSpace(cur) == "" {
		cur = "ask"
	}
	return cycleChoice(cur, []string{"ask", "allow", "deny"}, dir)
}

func displayLevel(s string) string {
	if strings.TrimSpace(s) == "" {
		return "ask"
	}
	return strings.ToLower(strings.TrimSpace(s))
}

func toolRowNames(cfg config.PermissionsConfig, seed []string) []string {
	seen := make(map[string]struct{}, len(seed)+len(cfg.Tools))
	names := make([]string, 0, len(seed)+len(cfg.Tools))
	for _, name := range seed {
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	var extras []string
	for name := range cfg.Tools {
		if _, ok := seen[name]; ok {
			continue
		}
		// MCP tools are configured under mcp.<server>.permissions, not here.
		if strings.HasPrefix(name, "mcp__") {
			continue
		}
		seen[name] = struct{}{}
		extras = append(extras, name)
	}
	sort.Strings(extras)
	return append(names, extras...)
}

func ensureToolsMap(cfg *config.PermissionsConfig, tools []string) {
	if cfg.Tools == nil {
		cfg.Tools = make(map[string]string, len(tools))
	}
	for _, name := range tools {
		if _, ok := cfg.Tools[name]; ok {
			continue
		}
		cfg.Tools[name] = ""
	}
}

func clonePerms(cfg config.PermissionsConfig) config.PermissionsConfig {
	out := cfg
	out.Tools = maps.Clone(cfg.Tools)
	if cfg.Rules != nil {
		out.Rules = make([]config.PermissionRule, len(cfg.Rules))
		for i, r := range cfg.Rules {
			out.Rules[i] = r
			out.Rules[i].Tools = maps.Clone(r.Tools)
		}
	}
	return out
}
