package agent_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
)

const minimalAgent = `---
name: go-expert
description: "Expert Go programmer"
---

You are an expert Go programmer.
`

const fullAgent = `---
name: rust-wizard
description: "Rust systems programmer"
model: anthropic/claude-sonnet-4-5
model_group: coding
tools:
  - read
  - write
  - edit
  - glob
permissions:
  bash: deny
  edit: allow
---

You are a Rust expert.

Focus on safe, idiomatic code.
`

const noNameAgent = `---
description: "No name in frontmatter"
---

Body here.
`

func TestParseAgentBytes_Minimal(t *testing.T) {
	def, err := agent.ParseAgentBytes([]byte(minimalAgent), "go-expert.md")
	if err != nil {
		t.Fatalf("ParseAgentBytes: %v", err)
	}

	if def.Name != "go-expert" {
		t.Errorf("name = %q, want %q", def.Name, "go-expert")
	}
	if def.Description != "Expert Go programmer" {
		t.Errorf("description = %q, want %q", def.Description, "Expert Go programmer")
	}
	if def.Mode != agent.ModeCustom {
		t.Errorf("mode = %q, want ModeCustom", def.Mode)
	}
	if !strings.Contains(def.SystemPrompt, "expert Go programmer") {
		t.Errorf("system prompt missing body text, got: %q", def.SystemPrompt)
	}
}

func TestParseAgentBytes_Full(t *testing.T) {
	def, err := agent.ParseAgentBytes([]byte(fullAgent), "rust-wizard.md")
	if err != nil {
		t.Fatalf("ParseAgentBytes: %v", err)
	}

	if def.Name != "rust-wizard" {
		t.Errorf("name = %q, want %q", def.Name, "rust-wizard")
	}
	if def.Model != "anthropic/claude-sonnet-4-5" {
		t.Errorf("model = %q, want %q", def.Model, "anthropic/claude-sonnet-4-5")
	}
	if def.ModelGroup != "coding" {
		t.Errorf("model_group = %q, want %q", def.ModelGroup, "coding")
	}
	if len(def.AllowedTools) != 4 {
		t.Errorf("tools count = %d, want 4", len(def.AllowedTools))
	}
	if def.PermPolicy.Bash != "deny" {
		t.Errorf("permissions.bash = %q, want %q", def.PermPolicy.Bash, "deny")
	}
	if def.PermPolicy.Edit != "allow" {
		t.Errorf("permissions.edit = %q, want %q", def.PermPolicy.Edit, "allow")
	}
	if !strings.Contains(def.SystemPrompt, "Rust expert") {
		t.Errorf("system prompt missing body: %q", def.SystemPrompt)
	}
}

func TestParseAgentBytes_NameFromFilename(t *testing.T) {
	// When frontmatter has no name, derive it from the source path.
	def, err := agent.ParseAgentBytes([]byte(noNameAgent), "/path/to/my-agent.md")
	if err != nil {
		t.Fatalf("ParseAgentBytes: %v", err)
	}
	if def.Name != "my-agent" {
		t.Errorf("name = %q, want %q (derived from filename)", def.Name, "my-agent")
	}
}

func TestParseAgentBytes_MissingFrontmatter(t *testing.T) {
	_, err := agent.ParseAgentBytes([]byte("No frontmatter here."), "bad.md")
	if err == nil {
		t.Error("expected error for missing frontmatter")
	}
}

func TestParseAgentBytes_UnterminatedFrontmatter(t *testing.T) {
	src := "---\nname: foo\ndescription: bar\n"
	_, err := agent.ParseAgentBytes([]byte(src), "unterminated.md")
	if err == nil {
		t.Error("expected error for unterminated frontmatter")
	}
}

func TestParseAgentFile_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "my-agent.md")
	if err := os.WriteFile(path, []byte(fullAgent), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}

	def, err := agent.ParseAgentFile(path)
	if err != nil {
		t.Fatalf("ParseAgentFile: %v", err)
	}
	if def.Source != path {
		t.Errorf("source = %q, want %q", def.Source, path)
	}
	if def.Name != "rust-wizard" {
		t.Errorf("name = %q", def.Name)
	}
}

func TestAgentFileTemplate_Parseable(t *testing.T) {
	tmpl := agent.AgentFileTemplate("test-agent", "A test agent")
	def, err := agent.ParseAgentBytes([]byte(tmpl), "test-agent.md")
	if err != nil {
		t.Fatalf("template not parseable: %v", err)
	}
	if def.Name != "test-agent" {
		t.Errorf("name = %q, want %q", def.Name, "test-agent")
	}
}
