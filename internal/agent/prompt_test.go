package agent_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/bash"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/list"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/read"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/write"
)

func TestBuildSystemPrompt_ContainsKeyElements(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(list.New())
	reg.Register(read.New())
	reg.Register(write.New())

	prompt := agent.BuildSystemPrompt(reg, "/tmp/ws")
	t.Log("System prompt:\n", prompt)

	checks := []string{
		"Ulmi",
		"Working directory:",
		"list",
		"read",
		"write",
		"tools",
		"<user_shell>",
	}
	for _, want := range checks {
		if !strings.Contains(prompt, want) {
			t.Errorf("system prompt missing %q\n---\n%s", want, prompt)
		}
	}
}

func TestBuildSystemPrompt_NoTools(t *testing.T) {
	prompt := agent.BuildSystemPrompt(nil, "/tmp/ws")
	if !strings.Contains(prompt, "Ulmi") {
		t.Errorf("prompt should still contain role even without tools: %q", prompt)
	}
}

func TestBuildSystemPrompt_DiscouragesGreenfieldExplore(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(list.New())
	prompt := agent.BuildSystemPromptForAgent(agent.BuildDef, reg, "/tmp/ws")
	for _, want := range []string{
		"greenfield",
		"do not spawn explore",
		"Stay inside this Working directory",
		"read or list after editing",
		"Never use `bash` with `ls`",
		"Do not repeat an identical tool call",
		"`read` those files directly",
	} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("build prompt missing %q:\n%s", want, prompt)
		}
	}
	if strings.Contains(prompt, "read or ls after editing") {
		t.Fatal("prompt should not suggest bash ls for verification")
	}
}

func TestBuildSystemPromptForAgent_PinsWorkspace(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(list.New())
	prompt := agent.BuildSystemPromptForAgent(agent.BuildDef, reg, "/tmp/pinned-x")
	if !strings.Contains(prompt, "Working directory: /tmp/pinned-x") {
		t.Fatalf("pinned cwd missing:\n%s", prompt)
	}
	// Byte-stable across rebuilds: no os.Getwd at render time.
	again := agent.BuildSystemPromptForAgent(agent.BuildDef, reg, "/tmp/pinned-x")
	if prompt != again {
		t.Fatal("prompt must be byte-identical across rebuilds")
	}
}

func TestBuildSystemPromptForAgent_EmptyWorkspaceIsUnknown(t *testing.T) {
	prompt := agent.BuildSystemPrompt(nil, "")
	if !strings.Contains(prompt, "Working directory: unknown") {
		t.Fatalf("empty workspace should render as unknown:\n%s", prompt)
	}
}

func TestBuildSystemPromptForWorkspace_PinsDirectory(t *testing.T) {
	prompt := agent.BuildSystemPromptForWorkspace(agent.BuildDef, nil, "/tmp/workspace-x")
	if !strings.Contains(prompt, "Working directory: /tmp/workspace-x") {
		t.Fatalf("workspace cwd missing:\n%s", prompt)
	}
	if !strings.Contains(prompt, "Stay inside the Working directory") {
		t.Fatalf("stay-inside guidance missing:\n%s", prompt)
	}
}

func TestBuildSystemPrompt_DoesNotEmbedFullToolDocs(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(bash.New())
	prompt := agent.BuildSystemPrompt(reg, "/tmp/ws")
	if strings.Contains(prompt, "When not to use:") || strings.Contains(prompt, "When to use:") {
		t.Fatal("system prompt must not embed full tool description.md")
	}
	if !strings.Contains(prompt, "bash") {
		t.Fatal("expected tool name in index")
	}
}

func TestBuildSystemPromptForWorkspace_Stable(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(bash.New())
	reg.Register(list.New())
	a := agent.BuildSystemPromptForWorkspace(agent.BuildDef, reg, "/tmp/ws")
	b := agent.BuildSystemPromptForWorkspace(agent.BuildDef, reg, "/tmp/ws")
	if a != b {
		t.Fatal("workspace prompt must be byte-identical across rebuilds")
	}
}

func TestBuildSystemPrompt_ToolIndexSorted(t *testing.T) {
	reg := tool.NewRegistry()
	reg.Register(write.New())
	reg.Register(list.New())
	prompt := agent.BuildSystemPromptForWorkspace(agent.BuildDef, reg, "/tmp/ws")
	li := strings.Index(prompt, "- **list**")
	wi := strings.Index(prompt, "- **write**")
	if li < 0 || wi < 0 || li > wi {
		t.Fatalf("tool index should list list before write:\n%s", prompt)
	}
}
