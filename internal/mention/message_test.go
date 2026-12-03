package mention_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/mention"
)

func TestBuildUserMessage_NoMentions(t *testing.T) {
	text := "tell me about the architecture"
	got := mention.BuildUserMessage(text, nil)
	if got != text {
		t.Errorf("expected unchanged text, got %q", got)
	}
}

func TestBuildUserMessage_WithFile(t *testing.T) {
	resolved := []mention.ResolvedContext{
		{Path: "main.go", Content: "package main\n", IsDir: false},
	}
	got := mention.BuildUserMessage("explain @main.go", resolved)

	if !strings.Contains(got, "<attached_files>") {
		t.Error("missing <attached_files> tag")
	}
	if !strings.Contains(got, `path="main.go"`) {
		t.Error("missing file path attribute")
	}
	if !strings.Contains(got, "package main") {
		t.Error("missing file content")
	}
	if !strings.Contains(got, "</attached_files>") {
		t.Error("missing </attached_files> tag")
	}
	// The original instruction should appear after the XML block.
	if !strings.Contains(got, "explain") {
		t.Error("original user text should appear in output")
	}
}

func TestBuildUserMessage_WithDirectory(t *testing.T) {
	resolved := []mention.ResolvedContext{
		{
			Path:    "internal/",
			Content: "  config.go\n  loader.go\n",
			IsDir:   true,
		},
	}
	got := mention.BuildUserMessage("list @internal/", resolved)

	if !strings.Contains(got, `type="directory"`) {
		t.Error("missing type=directory attribute for directory entry")
	}
	if !strings.Contains(got, "config.go") {
		t.Error("missing directory listing content")
	}
}

func TestDisplayUserContent_StripsAttachedFiles(t *testing.T) {
	stored := "<attached_files>\n<file path=\"server.py\">\nimport json\n</file>\n</attached_files>\n\nexplain"
	got := mention.DisplayUserContent(stored)
	if got != "explain" {
		t.Errorf("DisplayUserContent = %q, want %q", got, "explain")
	}
}

func TestDisplayUserContent_PassthroughWithoutAttachments(t *testing.T) {
	text := "plain question"
	if got := mention.DisplayUserContent(text); got != text {
		t.Errorf("DisplayUserContent = %q, want %q", got, text)
	}
}

func TestBuildUserMessage_AttachedFilesBeforeUserText(t *testing.T) {
	resolved := []mention.ResolvedContext{
		{Path: "a.go", Content: "content", IsDir: false},
	}
	got := mention.BuildUserMessage("describe @a.go please", resolved)

	attachedIdx := strings.Index(got, "<attached_files>")
	userTextIdx := strings.Index(got, "describe")
	if attachedIdx < 0 || userTextIdx < 0 {
		t.Fatalf("both sections should be present; attached=%d user=%d", attachedIdx, userTextIdx)
	}
	if attachedIdx > userTextIdx {
		t.Error("<attached_files> should appear before the user text")
	}
}
