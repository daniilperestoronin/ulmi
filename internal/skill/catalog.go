package skill

import (
	"fmt"
	"sort"
	"strings"
)

// Catalog tracks installed skills and which ones have their full instructions
// injected into the system prompt. Metadata for every skill is always cheap;
// bodies load only on explicit or automatic activation.
type Catalog struct {
	all         []Skill
	byName      map[string]Skill
	activated   map[string]bool
	globMatched map[string]bool
}

// NewCatalog creates a catalog from all loaded skills. globMatched lists skill
// names whose globs matched the workspace at startup (metadata tag only).
func NewCatalog(all []Skill, globMatched []string) *Catalog {
	byName := make(map[string]Skill, len(all))
	for _, s := range all {
		byName[s.Name] = s
	}
	glob := make(map[string]bool, len(globMatched))
	for _, name := range globMatched {
		glob[name] = true
	}
	return &Catalog{
		all:         all,
		byName:      byName,
		activated:   make(map[string]bool),
		globMatched: glob,
	}
}

// All returns every installed skill.
func (c *Catalog) All() []Skill {
	if c == nil {
		return nil
	}
	out := make([]Skill, len(c.all))
	copy(out, c.all)
	return out
}

// Activate marks a skill as active and returns it.
func (c *Catalog) Activate(name string) (Skill, error) {
	if c == nil {
		return Skill{}, fmt.Errorf("skill catalog unavailable")
	}
	s, ok := c.byName[name]
	if !ok {
		return Skill{}, fmt.Errorf("unknown skill %q", name)
	}
	c.activated[name] = true
	return s, nil
}

// Deactivate removes a skill from the active set.
func (c *Catalog) Deactivate(name string) {
	if c == nil {
		return
	}
	delete(c.activated, name)
}

// IsActivated reports whether the skill body is currently in the prompt.
func (c *Catalog) IsActivated(name string) bool {
	if c == nil {
		return false
	}
	return c.activated[name]
}

// GlobMatched reports whether a skill matched workspace globs at startup.
func (c *Catalog) GlobMatched(name string) bool {
	if c == nil {
		return false
	}
	return c.globMatched[name]
}

// Activated returns active skills sorted by descending priority.
func (c *Catalog) Activated() []Skill {
	if c == nil || len(c.activated) == 0 {
		return nil
	}
	out := make([]Skill, 0, len(c.activated))
	for name := range c.activated {
		if s, ok := c.byName[name]; ok {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Priority > out[j].Priority
	})
	return out
}

// Search returns skills whose name or description matches query (case-insensitive).
func (c *Catalog) Search(query string) []Skill {
	if c == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		out := c.All()
		sort.Slice(out, func(i, j int) bool {
			return out[i].Name < out[j].Name
		})
		return out
	}
	var out []Skill
	for _, s := range c.all {
		if strings.Contains(strings.ToLower(s.Name), q) ||
			strings.Contains(strings.ToLower(s.Description), q) {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Name < out[j].Name
	})
	return out
}

// PromptBlock returns the skills catalog and active bodies without a base prompt.
func (c *Catalog) PromptBlock() string {
	if c == nil || len(c.all) == 0 {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(InjectCatalog(c.all, c.globMatched))
	if active := c.Activated(); len(active) > 0 {
		sb.WriteString(InjectActive(active))
	}
	sb.WriteString("---\n\n")
	return sb.String()
}

// Inject prepends the skills catalog and any active skill bodies to prompt.
func (c *Catalog) Inject(prompt string) string {
	block := c.PromptBlock()
	if block == "" {
		return prompt
	}
	return block + prompt
}

// InjectCatalog formats the available-skills metadata section.
func InjectCatalog(skills []Skill, globMatched map[string]bool) string {
	if len(skills) == 0 {
		return ""
	}

	sorted := make([]Skill, len(skills))
	copy(sorted, skills)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Name < sorted[j].Name
	})

	var sb strings.Builder
	sb.WriteString("# Available Skills\n\n")
	sb.WriteString("Use `$skill-name` in your message or the `skill` tool to load instructions.\n\n")

	for _, s := range sorted {
		fmt.Fprintf(&sb, "- **%s**", s.Name)
		if s.Description != "" {
			fmt.Fprintf(&sb, " — %s", s.Description)
		}
		if s.Source != "" {
			fmt.Fprintf(&sb, " `(file: %s)`", s.Source)
		}
		switch {
		case globMatched[s.Name]:
			sb.WriteString(" `[glob: matched]`")
		case len(s.Globs) > 0:
			sb.WriteString(" `[glob: scoped]`")
		default:
			sb.WriteString(" `[manual]`")
		}
		if s.DisableModelInvocation {
			sb.WriteString(" `[explicit-only]`")
		}
		sb.WriteString("\n")
	}
	sb.WriteString("\n")
	return sb.String()
}

// InjectActive formats activated skill bodies.
func InjectActive(skills []Skill) string {
	if len(skills) == 0 {
		return ""
	}

	var sb strings.Builder
	sb.WriteString("# Active Skill Instructions\n\n")
	sb.WriteString("Follow these guidelines for the current task.\n\n")

	for _, s := range skills {
		fmt.Fprintf(&sb, "## Skill: %s", s.Name)
		if s.Description != "" {
			fmt.Fprintf(&sb, " — %s", s.Description)
		}
		sb.WriteString("\n\n")
		sb.WriteString(s.Content)
		sb.WriteString("\n\n")
	}
	return sb.String()
}
