package tool_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/bash"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/delete"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/edit"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/glob"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/grep"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/list"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/patch"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/question"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/read"
	skilltool "github.com/daniilperestoronin/ulmi/internal/tool/tools/skill"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/task"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/todo"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/webfetch"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/websearch"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/write"
)

type contractTool struct {
	name        string
	description string
	schema      string
}

func (t contractTool) Name() string        { return t.name }
func (t contractTool) Description() string { return t.description }
func (t contractTool) Schema() json.RawMessage {
	return json.RawMessage(t.schema)
}
func (contractTool) Run(context.Context, json.RawMessage) (string, error) {
	return "", nil
}

const validSections = "When to use:\n- x\n\nWhen not to use:\n- y\n\nBehavior and limits:\n- z"

func TestRenderDescription_ReplacesRuntimeValues(t *testing.T) {
	got, err := tool.RenderDescription(
		"Timeout: {{timeout}}; shell: {{shell}}.",
		map[string]string{"timeout": "30s", "shell": "zsh"},
	)
	if err != nil {
		t.Fatalf("RenderDescription() error = %v", err)
	}
	if got != "Timeout: 30s; shell: zsh." {
		t.Fatalf("RenderDescription() = %q", got)
	}
}

func TestRenderDescription_RejectsInvalidPlaceholders(t *testing.T) {
	tests := []struct {
		name     string
		template string
		values   map[string]string
	}{
		{name: "missing value", template: "{{timeout}}", values: nil},
		{name: "malformed", template: "{{timeout", values: map[string]string{"timeout": "30"}},
		{name: "invalid name", template: "{{bad-name}}", values: map[string]string{"bad-name": "x"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tool.RenderDescription(tt.template, tt.values); err == nil {
				t.Fatal("RenderDescription() error = nil")
			}
		})
	}
}

func TestMustRenderDescription_ReturnsRendered(t *testing.T) {
	t.Parallel()
	got := tool.MustRenderDescription("n={{n}}", map[string]string{"n": "1"})
	if got != "n=1" {
		t.Fatalf("MustRenderDescription() = %q", got)
	}
}

func TestMustRenderDescription_PanicsOnInvalidTemplate(t *testing.T) {
	t.Parallel()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic")
		}
		msg, ok := r.(string)
		if !ok || !strings.Contains(msg, "tool: render description") {
			t.Fatalf("panic = %#v", r)
		}
	}()
	tool.MustRenderDescription("{{missing}}", nil)
}

func TestValidateDefinition_AcceptsValidContract(t *testing.T) {
	candidate := contractTool{
		name:        "read",
		description: validSections,
		schema: `{
			"type":"object",
			"additionalProperties":false,
			"properties":{"path":{"type":"string","minLength":1,"description":"File path."}},
			"required":["path"]
		}`,
	}
	if err := tool.ValidateDefinition(candidate); err != nil {
		t.Fatalf("ValidateDefinition() error = %v", err)
	}
}

func TestValidateDefinition_RejectsInvalidContracts(t *testing.T) {
	tests := []struct {
		name string
		tool contractTool
		want string
	}{
		{
			name: "empty description",
			tool: contractTool{name: "x", schema: `{"type":"object"}`},
			want: "description is empty",
		},
		{
			name: "missing section",
			tool: contractTool{
				name:        "x",
				description: "When to use:\n- a\n\nBehavior and limits:\n- b",
				schema:      `{"type":"object","properties":{}}`,
			},
			want: "When not to use:",
		},
		{
			name: "empty property description",
			tool: contractTool{
				name:        "x",
				description: validSections,
				schema:      `{"type":"object","properties":{"path":{"type":"string"}}}`,
			},
			want: "property description is empty",
		},
		{
			name: "invalid json",
			tool: contractTool{name: "x", description: validSections, schema: `{`},
			want: "schema",
		},
		{
			name: "undefined required property",
			tool: contractTool{
				name: "x", description: validSections,
				schema: `{"type":"object","properties":{},"required":["path"]}`,
			},
			want: "undefined property",
		},
		{
			name: "default outside enum",
			tool: contractTool{
				name: "x", description: validSections,
				schema: `{"type":"object","properties":{"mode":{"type":"string","description":"Mode.","enum":["a"],"default":"b"}}}`,
			},
			want: "not present in enum",
		},
		{
			name: "top-level oneOf",
			tool: contractTool{
				name: "x", description: validSections,
				schema: `{"type":"object","properties":{"path":{"type":"string","description":"P."}},"oneOf":[{"required":["path"]}]}`,
			},
			want: "top-level oneOf",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tool.ValidateDefinition(tt.tool)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ValidateDefinition() error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestValidateDefinition_BuiltinTools(t *testing.T) {
	todoRead, todoWrite := todo.NewPair()
	tools := []tool.Tool{
		read.New(),
		write.New(),
		edit.New(),
		delete.New(),
		glob.New(),
		grep.New(),
		list.New(),
		bash.New(),
		todoRead,
		todoWrite,
		patch.New(),
		webfetch.New(),
		websearch.New(),
		question.New(nil),
		skilltool.New(nil),
		task.NewWithFactory(func(context.Context, int) (task.Runner, error) {
			return nil, nil
		}),
	}
	for _, tl := range tools {
		if err := tool.ValidateDefinition(tl); err != nil {
			t.Errorf("%s: %v", tl.Name(), err)
		}
	}
}
