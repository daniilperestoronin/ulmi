package proj

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/tokencounter"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

// ContextInput is the session snapshot /context needs.
type ContextInput struct {
	Model            string
	History          []llm.Message
	Streaming        bool
	LastAssistant    string
	ToolDefs         []llm.ToolDefinition
	Skills           *skill.Catalog
	ContextWindow    int
	SessionTokens    int
	AutoCompactAt    int
	MaxOutput        int
	CacheReadTokens  int
	CacheWriteTokens int
	CacheHitRate     float64
}

// BuildContextData estimates current context-window fill for /context.
func BuildContextData(in ContextInput) status.ContextData {
	counter := tokencounter.New(in.Model)

	var systemMsg, historyMsgs []llm.Message
	i := 0
	for i < len(in.History) && in.History[i].Role == llm.RoleSystem {
		systemMsg = append(systemMsg, in.History[i])
		i++
	}
	historyMsgs = in.History[i:]

	systemTokens := counter.EstimateMessages(systemMsg)
	historyTokens := counter.EstimateMessages(historyMsgs)
	if in.Streaming && in.LastAssistant != "" {
		historyTokens += counter.Estimate(in.LastAssistant)
	}
	toolsTokens := EstimateToolDefinitions(counter, in.ToolDefs)
	skillsTokens := EstimateActivatedSkills(counter, in.Skills)

	sections := []status.ContextSection{
		{Label: "System prompt", Tokens: systemTokens},
		{Label: "Tool schemas", Tokens: toolsTokens},
		{Label: "Conversation", Tokens: historyTokens},
	}
	if skillsTokens > 0 {
		sections = append(sections, status.ContextSection{
			Label:  "Skills (in system)",
			Tokens: skillsTokens,
		})
	}

	estimated := systemTokens + toolsTokens + historyTokens
	return status.ContextData{
		Model:            in.Model,
		ContextWindow:    in.ContextWindow,
		EstimatedTotal:   estimated,
		SessionTokens:    in.SessionTokens,
		AutoCompactAt:    in.AutoCompactAt,
		MessageCount:     len(in.History),
		MaxOutput:        in.MaxOutput,
		CacheReadTokens:  in.CacheReadTokens,
		CacheWriteTokens: in.CacheWriteTokens,
		CacheHitRate:     in.CacheHitRate,
		Sections:         sections,
		CompactHint:      ContextCompactHint(estimated, in.ContextWindow, in.AutoCompactAt, in.SessionTokens),
	}
}

// EstimateToolDefinitions counts tokens in tool JSON schemas.
func EstimateToolDefinitions(counter *tokencounter.Counter, defs []llm.ToolDefinition) int {
	if len(defs) == 0 {
		return 0
	}
	raw, err := json.Marshal(defs)
	if err != nil {
		var total int
		for _, d := range defs {
			total += counter.Estimate(d.Name) + counter.Estimate(d.Description) + counter.Estimate(string(d.Parameters))
		}
		return total
	}
	return counter.Estimate(string(raw))
}

// EstimateActivatedSkills counts tokens in activated skill bodies.
func EstimateActivatedSkills(counter *tokencounter.Counter, catalog *skill.Catalog) int {
	if catalog == nil {
		return 0
	}
	active := catalog.Activated()
	if len(active) == 0 {
		return 0
	}
	var b strings.Builder
	for _, s := range active {
		b.WriteString(s.Name)
		b.WriteByte('\n')
		b.WriteString(s.Content)
		b.WriteByte('\n')
	}
	return counter.Estimate(b.String())
}

// ContextCompactHint is the status line for the context overlay.
func ContextCompactHint(estimated, window, autoCompactAt, sessionTokens int) string {
	switch {
	case window > 0 && estimated >= int(float64(window)*0.9):
		return "Context nearly full — run /compact soon."
	case window > 0 && estimated >= int(float64(window)*0.7):
		return "Context filling up — consider /compact before a large task."
	case autoCompactAt > 0 && sessionTokens >= autoCompactAt:
		return "Session usage past auto-compact threshold."
	case autoCompactAt > 0 && sessionTokens >= int(float64(autoCompactAt)*0.8):
		return fmt.Sprintf("Approaching auto-compact (%s).", FormatK(autoCompactAt))
	default:
		return "Context looks healthy."
	}
}

// FormatK returns a short human-readable representation of a token count.
func FormatK(n int) string {
	if n >= 1000 {
		return fmt.Sprintf("%.1fK", float64(n)/1000)
	}
	return strconv.Itoa(n)
}
