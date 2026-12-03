package agent

import (
	"fmt"
	"path/filepath"
	"strings"
)

// SubagentCatalog merges built-in sub-agent presets with user-defined sub-agents.
type SubagentCatalog struct {
	agents map[string]Def
	order  []string
}

// NewSubagentCatalog builds a catalog from built-in presets and user agents.
func NewSubagentCatalog(userAgents []Def) *SubagentCatalog {
	c := &SubagentCatalog{agents: make(map[string]Def)}
	for _, d := range BuiltinSubagents() {
		c.register(d)
	}
	for _, d := range userAgents {
		if d.Subagent {
			c.register(d)
		}
	}
	return c
}

func (c *SubagentCatalog) register(d Def) {
	if _, exists := c.agents[d.Name]; !exists {
		c.order = append(c.order, d.Name)
	}
	c.agents[d.Name] = d
}

// Lookup returns a sub-agent definition by name.
func (c *SubagentCatalog) Lookup(name string) (Def, bool) {
	d, ok := c.agents[name]
	return d, ok
}

// Visible returns non-hidden sub-agents for tool descriptions and UI.
func (c *SubagentCatalog) Visible() []Def {
	out := make([]Def, 0, len(c.order))
	for _, name := range c.order {
		d := c.agents[name]
		if !d.Hidden {
			out = append(out, d)
		}
	}
	return out
}

// All returns every sub-agent including hidden presets.
func (c *SubagentCatalog) All() []Def {
	out := make([]Def, 0, len(c.order))
	for _, name := range c.order {
		out = append(out, c.agents[name])
	}
	return out
}

// Names returns visible sub-agent names.
func (c *SubagentCatalog) Names() []string {
	visible := c.Visible()
	names := make([]string, len(visible))
	for i, d := range visible {
		names[i] = d.Name
	}
	return names
}

// DescriptionLines returns human-readable lines for the task tool schema.
func (c *SubagentCatalog) DescriptionLines() []string {
	var lines []string
	for _, d := range c.Visible() {
		lines = append(lines, fmt.Sprintf("- %s: %s", d.Name, d.Description))
	}
	return lines
}

func matchTaskPattern(pattern, name string) bool {
	if pattern == "" {
		return false
	}
	if pattern == "*" {
		return true
	}
	if strings.HasSuffix(pattern, "*") {
		prefix := strings.TrimSuffix(pattern, "*")
		return strings.HasPrefix(name, prefix)
	}
	ok, _ := filepath.Match(pattern, name)
	return ok || pattern == name
}
