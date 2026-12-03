package list_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func TestNewModelsModel_NoBuiltinSection(t *testing.T) {
	models := []llm.ModelInfo{
		{ID: "ollama/qwen3-coder", Provider: "ollama", Name: "qwen3-coder"},
		{ID: "myproxy/custom", Provider: "myproxy", Name: "custom"},
	}
	m := list.NewModelsModel(models, nil, "ollama/qwen3-coder")
	m.SetSize(80, 24)
	view := m.View(theme.CatppuccinMocha)
	if strings.Contains(view, "Built-in") {
		t.Error("picker must not label configured models as Built-in")
	}
	if !strings.Contains(view, "── Models ──") {
		t.Error("ungrouped configured models should appear under Models section")
	}
	if !strings.Contains(view, "ollama/qwen3-coder") {
		t.Error("expected configured model in picker view")
	}
}

func TestNewModelsModel_GroupsAndOther(t *testing.T) {
	models := []llm.ModelInfo{
		{ID: "ollama/a", Provider: "ollama", Name: "a"},
		{ID: "ollama/b", Provider: "ollama", Name: "b"},
	}
	groups := []llm.Group{{
		Name:        "fast",
		Description: "quick",
		Models:      []string{"ollama/a"},
	}}
	m := list.NewModelsModel(models, groups, "ollama/a")
	m.SetSize(80, 24)
	view := m.View(theme.CatppuccinMocha)
	if strings.Contains(view, "Built-in") {
		t.Error("must not show Built-in section")
	}
	if !strings.Contains(view, "── Other ──") {
		t.Error("ungrouped models with groups present should use Other section")
	}
}
