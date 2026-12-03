package status_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

func TestContextModel_View_ContainsBreakdown(t *testing.T) {
	m := status.NewContextModel(status.ContextData{
		Model:            "ollama/qwen3",
		ContextWindow:    128_000,
		EstimatedTotal:   12_800,
		SessionTokens:    4_000,
		AutoCompactAt:    100_000,
		MessageCount:     8,
		MaxOutput:        8_192,
		CacheReadTokens:  9_000,
		CacheWriteTokens: 2_000,
		CacheHitRate:     0.9,
		Sections: []status.ContextSection{
			{Label: "System prompt", Tokens: 2_000},
			{Label: "Tool schemas", Tokens: 3_000},
			{Label: "Conversation", Tokens: 7_800},
		},
		CompactHint: "Context looks healthy.",
	})
	m.SetSize(80)

	out := m.View(theme.CatppuccinMocha)
	for _, want := range []string{
		"Context Window",
		"ollama/qwen3",
		"System prompt",
		"Tool schemas",
		"Conversation",
		"Auto-compact",
		"Context looks healthy.",
		"Cache hit rate",
		"90%",
		"Cache read",
		"Cache write",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("View missing %q\n%s", want, out)
		}
	}
}

func TestContextModel_View_HidesCacheWhenZero(t *testing.T) {
	m := status.NewContextModel(status.ContextData{
		Model:          "ollama/qwen3",
		ContextWindow:  128_000,
		EstimatedTotal: 1_000,
		MessageCount:   2,
	})
	m.SetSize(80)
	out := m.View(theme.CatppuccinMocha)
	for _, hide := range []string{"Cache hit rate", "Cache read", "Cache write"} {
		if strings.Contains(out, hide) {
			t.Errorf("View should hide %q when unused\n%s", hide, out)
		}
	}
}

func TestStatusPanelModel_View_ContainsSections(t *testing.T) {
	m := status.NewStatusPanelModel(status.StatusPanelData{
		Dir:           "/tmp/proj",
		Model:         "anthropic/claude-sonnet",
		Agent:         "build",
		Mode:          "plan",
		PermPreset:    "accept_edits",
		ContextUsed:   10_000,
		ContextWindow: 200_000,
		InputTokens:   8_000,
		OutputTokens:  2_000,
		Cost:          0.0123,
		ToolCalls:     5,
		MCPConnected:  1,
		MCPTotal:      2,
		MCPServers: []status.MCPServerStatus{
			{Name: "github", Status: "connected"},
			{Name: "fs", Status: "disabled"},
		},
	})
	m.SetSize(80)

	out := m.View(theme.CatppuccinMocha)
	for _, want := range []string{
		"Session Status",
		"anthropic/claude-sonnet",
		"plan",
		"accept_edits",
		"MCP",
		"github",
		"connected",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("View missing %q\n%s", want, out)
		}
	}
}
