// Package skill implements the Skills feature: markdown files in
// .ulmi/skills/, .opencode/skills/, .claude/skills/, .agents/skills/
// (and global equivalents under ~/.config/ulmi/skills/, ~/.claude/skills/, etc.)
// that are automatically injected into the agent system prompt when the
// conversation references files matching the skill's glob patterns.
//
// Skill file format (markdown + YAML frontmatter):
//
//	---
//	name: go-testing
//	description: "Guidelines for writing Go tests"
//	globs:
//	  - "**/*_test.go"
//	  - "**/testdata/**"
//	priority: 100
//	---
//
//	# Go Testing Guidelines
//
//	When writing Go tests, follow these conventions:
//	- Use table-driven tests.
//	- Name test files with the _test.go suffix.
package skill

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Skill represents a single skill definition loaded from a markdown file.
type Skill struct {
	// Name is a short identifier shown in logs (derived from filename if absent).
	Name string
	// Description is a brief summary of what the skill covers.
	Description string
	// Globs is the list of file patterns this skill applies to.
	// Patterns support ** for recursive matching (e.g. "**/*_test.go").
	Globs []string
	// Priority controls injection order when multiple skills match.
	// Higher priority skills are injected first. Default is 0.
	Priority int
	// DisableModelInvocation prevents automatic activation via glob matching.
	// The skill can still be invoked explicitly with $skill-name or the skill tool.
	DisableModelInvocation bool
	// Content is the markdown body of the skill file (the actual guidelines).
	Content string
	// Source is the absolute path to the skill file.
	Source string
}

// frontmatter holds the YAML metadata at the top of a skill file.
type frontmatter struct {
	Name                   string   `yaml:"name"`
	Description            string   `yaml:"description"`
	Globs                  []string `yaml:"globs"`
	Priority               int      `yaml:"priority"`
	DisableModelInvocation bool     `yaml:"disable-model-invocation"`
}

const sep = "---"

// ParseSkillFile reads a markdown skill file from path.
func ParseSkillFile(path string) (Skill, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, fmt.Errorf("read %s: %w", path, err)
	}
	return ParseSkillBytes(data, path)
}

// ParseSkillBytes parses a skill definition from raw bytes.
// source is used to populate Skill.Source and to derive the name when the
// frontmatter name field is absent.
func ParseSkillBytes(data []byte, source string) (Skill, error) {
	fm, body, err := splitFrontmatter(data)
	if err != nil {
		return Skill{}, fmt.Errorf("%s: %w", source, err)
	}

	name := fm.Name
	if name == "" {
		base := filepath.Base(source)
		if strings.EqualFold(base, "SKILL.md") {
			name = filepath.Base(filepath.Dir(source))
		} else {
			name = strings.TrimSuffix(base, filepath.Ext(base))
		}
	}

	return Skill{
		Name:                   name,
		Description:            fm.Description,
		Globs:                  fm.Globs,
		Priority:               fm.Priority,
		DisableModelInvocation: fm.DisableModelInvocation,
		Content:                strings.TrimSpace(body),
		Source:                 source,
	}, nil
}

// splitFrontmatter separates YAML frontmatter from the markdown body.
// Returns (frontmatter, body, nil) on success.
func splitFrontmatter(data []byte) (frontmatter, string, error) {
	content := strings.TrimLeft(string(data), "\n\r")

	if !strings.HasPrefix(content, sep) {
		return frontmatter{}, "", fmt.Errorf("missing YAML frontmatter: file must start with ---")
	}

	rest := content[len(sep):]

	closingIdx := strings.Index(rest, "\n"+sep)
	if closingIdx < 0 {
		return frontmatter{}, "", fmt.Errorf("unterminated frontmatter: no closing ---")
	}

	yamlSrc := rest[:closingIdx]
	body := rest[closingIdx+1+len(sep):]
	body = strings.TrimPrefix(body, "\n")

	var fm frontmatter
	if err := yaml.Unmarshal(bytes.TrimSpace([]byte(yamlSrc)), &fm); err != nil {
		return frontmatter{}, "", fmt.Errorf("parse frontmatter YAML: %w", err)
	}

	return fm, body, nil
}
