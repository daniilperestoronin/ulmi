package agent

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

// frontmatter holds the YAML metadata parsed from the top of an agent markdown file.
//
// Agent files use the following format:
//
//	---
//	name: go-expert
//	description: "Expert Go programmer and code reviewer"
//	model: anthropic/claude-sonnet-4-5
//	tools:
//	  - read
//	  - write
//	  - edit
//	  - glob
//	  - grep
//	  - ls
//	permissions:
//	  bash: ask
//	  edit: allow
//	---
//
//	You are an expert Go programmer…
type frontmatter struct {
	Name        string                   `yaml:"name"`
	Description string                   `yaml:"description"`
	Model       string                   `yaml:"model,omitempty"`
	ModelGroup  string                   `yaml:"model_group,omitempty"`
	Tools       []string                 `yaml:"tools,omitempty"`
	Permissions config.PermissionsConfig `yaml:"permissions,omitempty"`
	Subagent    bool                     `yaml:"subagent,omitempty"`
	Background  bool                     `yaml:"background,omitempty"`
	Readonly    bool                     `yaml:"readonly,omitempty"`
	Hidden      bool                     `yaml:"hidden,omitempty"`
	Rubric      string                   `yaml:"rubric,omitempty"`
}

const frontmatterSep = "---"

// ParseAgentFile reads a markdown agent definition from path and returns
// the corresponding Def.
//
// The file must begin with a YAML frontmatter block delimited by "---" lines.
// Everything after the closing "---" is used as the agent's system prompt.
//
// If Name is absent from the frontmatter, the file's base name (without
// extension) is used as the agent name.
func ParseAgentFile(path string) (Def, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Def{}, fmt.Errorf("read %s: %w", path, err)
	}
	return ParseAgentBytes(data, path)
}

// ParseAgentBytes parses an agent definition from raw bytes.
// source is used to populate Def.Source and (when frontmatter Name is absent)
// to derive the agent name.
func ParseAgentBytes(data []byte, source string) (Def, error) {
	fm, body, err := splitFrontmatter(data)
	if err != nil {
		return Def{}, fmt.Errorf("%s: %w", source, err)
	}

	name := fm.Name
	if name == "" {
		// Fall back to filename without extension.
		base := filepath.Base(source)
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}

	if name == "" {
		return Def{}, fmt.Errorf("%s: agent name is required (set 'name' in frontmatter or use a non-empty filename)", source)
	}

	def := Def{
		Name:         name,
		Description:  fm.Description,
		Mode:         ModeCustom,
		AllowedTools: fm.Tools,
		PermPolicy:   fm.Permissions,
		SystemPrompt: strings.TrimSpace(body),
		Model:        fm.Model,
		ModelGroup:   fm.ModelGroup,
		Source:       source,
		Subagent:     fm.Subagent,
		Background:   fm.Background,
		Readonly:     fm.Readonly,
		Hidden:       fm.Hidden,
		Rubric:       fm.Rubric,
	}

	return def, nil
}

// splitFrontmatter separates YAML frontmatter from the markdown body.
// Returns (frontmatter, body, nil) on success.
// Returns an error when the file does not begin with "---".
func splitFrontmatter(data []byte) (frontmatter, string, error) {
	content := strings.TrimLeft(string(data), "\n\r")

	if !strings.HasPrefix(content, frontmatterSep) {
		return frontmatter{}, "", fmt.Errorf("missing YAML frontmatter: file must start with ---")
	}

	// Strip the leading "---"
	rest := content[len(frontmatterSep):]

	// Find the closing "---"
	closingIdx := strings.Index(rest, "\n"+frontmatterSep)
	if closingIdx < 0 {
		return frontmatter{}, "", fmt.Errorf("unterminated frontmatter: no closing ---")
	}

	yamlSrc := rest[:closingIdx]
	body := rest[closingIdx+1+len(frontmatterSep):]

	// Strip optional newline immediately after closing separator.
	body = strings.TrimPrefix(body, "\n")

	var fm frontmatter
	if err := yaml.Unmarshal(bytes.TrimSpace([]byte(yamlSrc)), &fm); err != nil {
		return frontmatter{}, "", fmt.Errorf("parse frontmatter YAML: %w", err)
	}

	return fm, body, nil
}

// AgentFileTemplate returns the content of a template agent markdown file
// with the given name and description.
// Callers write this to .ulmi/agents/<name>.md.
func AgentFileTemplate(name, description string) string { //nolint:revive // FileTemplate is too vague for agent markdown.
	if description == "" {
		description = fmt.Sprintf("Custom agent: %s", name)
	}
	return fmt.Sprintf(`---
name: %s
description: %q
# Uncomment to pin a model:
# model: anthropic/claude-sonnet-4-5
# Or use a model group:
# model_group: coding
# Restrict tools (omit for all tools):
# tools:
#   - read
#   - write
#   - edit
#   - glob
#   - grep
#   - ls
#   - bash
permissions:
  bash: ask
  edit: allow
---

You are %s, a specialized AI coding assistant.

# Your role

Describe the agent's expertise and focus area here.

# Instructions

- Add specific behaviour guidelines for this agent.
- Keep instructions concise and actionable.
`, name, description, name)
}
