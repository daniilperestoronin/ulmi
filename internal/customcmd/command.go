// Package customcmd loads user-defined slash commands from markdown files with
// YAML frontmatter. Commands are discovered from .ulmi/commands/,
// .cursor/commands/, .claude/commands/, .opencode/commands/ (project and global).
package customcmd

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Command is a user-defined slash command loaded from a markdown file.
type Command struct {
	// Name is the command identifier (derived from the filename when absent).
	Name string
	// Description is shown in autocomplete and /help.
	Description string
	// Agent switches the active agent when the command runs (optional).
	Agent string
	// Model switches the active model when the command runs (optional).
	Model string
	// AllowedTools restricts tools for this invocation (optional).
	AllowedTools []string
	// ArgumentHint is shown in autocomplete (e.g. "[package]").
	ArgumentHint string
	// Template is the markdown body expanded and sent as a user message.
	Template string
	// Source is the absolute path to the command file.
	Source string
}

type frontmatter struct {
	Description  string   `yaml:"description"`
	Agent        string   `yaml:"agent"`
	Model        string   `yaml:"model"`
	AllowedTools []string `yaml:"allowed-tools"`
	ArgumentHint string   `yaml:"argument-hint"`
}

const sep = "---"

// ParseFile reads and parses a command definition from path.
func ParseFile(path string) (Command, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Command{}, fmt.Errorf("read %s: %w", path, err)
	}
	return ParseBytes(data, path)
}

// ParseBytes parses a command definition from raw bytes.
// source is used for Command.Source and to derive Name when absent.
func ParseBytes(data []byte, source string) (Command, error) {
	fm, body, err := splitFrontmatter(data)
	if err != nil {
		return Command{}, fmt.Errorf("%s: %w", source, err)
	}

	name := commandNameFromSource(source)
	if name == "" {
		return Command{}, fmt.Errorf("%s: invalid command filename", source)
	}

	return Command{
		Name:         name,
		Description:  fm.Description,
		Agent:        fm.Agent,
		Model:        fm.Model,
		AllowedTools: fm.AllowedTools,
		ArgumentHint: fm.ArgumentHint,
		Template:     strings.TrimSpace(body),
		Source:       source,
	}, nil
}

func commandNameFromSource(source string) string {
	base := filepath.Base(source)
	if base == "" || base == "." || base == ".." {
		return ""
	}
	ext := filepath.Ext(base)
	if ext != ".md" {
		return ""
	}
	return strings.TrimSuffix(base, ext)
}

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
