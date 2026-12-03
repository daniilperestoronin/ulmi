package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestBuildToolRegistry_DefinitionsSatisfyContracts(t *testing.T) {
	reg := buildToolRegistry(nil)
	for _, candidate := range reg.Tools() {
		t.Run(candidate.Name(), func(t *testing.T) {
			if err := tool.ValidateDefinition(candidate); err != nil {
				t.Fatalf("ValidateDefinition() error = %v", err)
			}
			for _, section := range []string{
				"When to use:",
				"When not to use:",
				"Behavior and limits:",
			} {
				if !strings.Contains(candidate.Description(), section) {
					t.Errorf("Description() missing %q", section)
				}
			}
			if strings.Contains(candidate.Description(), "{{") {
				t.Error("Description() contains an unresolved placeholder")
			}

			var schema map[string]any
			if err := json.Unmarshal(candidate.Schema(), &schema); err != nil {
				t.Fatalf("unmarshal schema: %v", err)
			}
			if schema["additionalProperties"] != false {
				t.Error("schema must set additionalProperties:false")
			}
		})
	}
}

func TestRegisterSkillTool_SkipsEmptyCatalog(t *testing.T) {
	reg := tool.NewRegistry()
	registerSkillTool(reg, skill.NewCatalog(nil, nil))
	if _, ok := reg.Get("skill"); ok {
		t.Fatal("skill tool must not be registered when catalog is empty")
	}
}

func TestRegisterSkillTool_RegistersWhenSkillsExist(t *testing.T) {
	reg := tool.NewRegistry()
	catalog := skill.NewCatalog([]skill.Skill{
		{Name: "go-testing", Content: "Write table tests."},
	}, nil)
	registerSkillTool(reg, catalog)
	if _, ok := reg.Get("skill"); !ok {
		t.Fatal("skill tool must be registered when catalog has skills")
	}
}

func TestRegisterSkillTool_NilSafe(t *testing.T) {
	registerSkillTool(nil, nil)
	reg := tool.NewRegistry()
	registerSkillTool(reg, nil)
	if _, ok := reg.Get("skill"); ok {
		t.Fatal("skill tool must not be registered for nil catalog")
	}
}
