// Package skilltool implements the native "skill" tool that loads skill instructions.
package skilltool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/skill"
)

const toolName = "skill"

// Activator loads skill instructions into the active set.
type Activator interface {
	Activate(name string) (skill.Skill, error)
	All() []skill.Skill
}

// Tool implements the native skill loader for the agent.
type Tool struct {
	activator Activator
}

// New creates a skill tool backed by the given activator (typically *skill.Catalog).
func New(activator Activator) *Tool {
	return &Tool{activator: activator}
}

// Name returns the tool identifier.
func (t *Tool) Name() string { return toolName }

// Description returns the tool description, including available skill names.
func (t *Tool) Description() string {
	var sb strings.Builder
	sb.WriteString("Load a skill's full instructions into context by name.\n\n")
	sb.WriteString("When to use:\n")
	sb.WriteString("- A task matches a listed skill's domain; call this immediately, then follow the loaded instructions.\n\n")
	sb.WriteString("When not to use:\n")
	sb.WriteString("- Do not invent skill names that are not listed.\n")
	sb.WriteString("- Do not call this tool when no skills are installed.\n\n")
	sb.WriteString("Behavior and limits:\n")
	sb.WriteString("- A skill packages domain-specific guidance and steps for a particular kind of task.\n")
	sb.WriteString("- Use only names from the available list (or the system prompt when the catalog is unavailable).\n")

	if t.activator == nil {
		sb.WriteString("- Available skills are listed in the system prompt.\n")
		return sb.String()
	}
	all := t.activator.All()
	if len(all) == 0 {
		sb.WriteString("- No skills are installed.\n")
		return sb.String()
	}
	sb.WriteString("\nAvailable skills:\n")
	for _, s := range all {
		if s.Description != "" {
			fmt.Fprintf(&sb, "- %s: %s\n", s.Name, s.Description)
		} else {
			fmt.Fprintf(&sb, "- %s\n", s.Name)
		}
	}
	return sb.String()
}

// Schema returns the JSON schema for the skill tool arguments.
func (t *Tool) Schema() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"name": {
				"type": "string",
				"minLength": 1,
				"description": "Name of the skill to load (see Available Skills in the system prompt)."
			}
		},
		"required": ["name"]
	}`)
}

type params struct {
	Name string `json:"name"`
}

// Run activates the skill and returns its instruction body.
func (t *Tool) Run(_ context.Context, raw json.RawMessage) (string, error) {
	if t.activator == nil {
		return "", fmt.Errorf("skill catalog unavailable")
	}
	var p params
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("parse params: %w", err)
	}
	if p.Name == "" {
		return "", fmt.Errorf("name is required")
	}
	s, err := t.activator.Activate(p.Name)
	if err != nil {
		return "", fmt.Errorf("%w%s", err, availableSkillsHint(t.activator.All()))
	}
	if s.Content == "" {
		return fmt.Sprintf("Skill %q activated (no additional instructions).", s.Name), nil
	}
	return s.Content, nil
}

func availableSkillsHint(all []skill.Skill) string {
	if len(all) == 0 {
		return "; no skills are installed — do not invent skill names"
	}
	names := make([]string, 0, len(all))
	for _, s := range all {
		names = append(names, s.Name)
	}
	return "; available: " + strings.Join(names, ", ")
}
