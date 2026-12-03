package list_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/theme"

	"github.com/charmbracelet/x/ansi"

	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func TestDetailsModel_View_ShowsCacheAndLastTurn(t *testing.T) {
	m := list.NewDetailsModel(list.DetailsData{
		Model:            "openai/gpt-4.1",
		Agent:            "build",
		Tokens:           1500,
		InputTokens:      1000,
		OutputTokens:     200,
		CacheReadTokens:  250,
		CacheWriteTokens: 50,
		Cost:             0.012345,
		ToolCalls:        3,
		LastTurnLine:     "tokens: 1.0k↑ 200↓ · $0.0040",
		Note:             "Cost estimated at list rates",
	})
	m.SetSize(80)

	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	for _, want := range []string{
		"openai/gpt-4.1",
		"1000",
		"200",
		"Cache read",
		"250",
		"Cache write",
		"Last turn",
		"1.0k↑",
		"Cost estimated at list rates",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("details view missing %q; got: %q", want, plain)
		}
	}
}

func TestDetailsModel_View_HidesCacheWhenZero(t *testing.T) {
	m := list.NewDetailsModel(list.DetailsData{
		Model: "m", Agent: "a", Tokens: 10, InputTokens: 8, OutputTokens: 2,
	})
	m.SetSize(60)
	plain := ansi.Strip(m.View(theme.CatppuccinMocha))
	if strings.Contains(plain, "Cache read") || strings.Contains(plain, "Last turn") {
		t.Errorf("unexpected cache/last-turn rows: %q", plain)
	}
}
