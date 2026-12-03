package overlay

import (
	"encoding/json"
	"fmt"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/skill"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
)

// ToggleSkill activates or deactivates name. changed is false when the catalog
// is nil or Activate fails.
func ToggleSkill(cat *skill.Catalog, name string) (notice string, refresh, changed bool) {
	if cat == nil {
		return "", false, false
	}
	if cat.IsActivated(name) {
		cat.Deactivate(name)
		return fmt.Sprintf("✦ Skill deactivated: %s", name), true, true
	}
	if _, err := cat.Activate(name); err != nil {
		return "", false, false
	}
	return fmt.Sprintf("✦ Skill activated: %s", name), true, true
}

// MentionSkills activates $skill mentions in text and returns chat notices.
func MentionSkills(cat *skill.Catalog, text string) (notices []string, refresh bool) {
	if cat == nil {
		return nil, false
	}
	for _, name := range skill.ParseMentions(text) {
		if cat.IsActivated(name) {
			continue
		}
		if _, err := cat.Activate(name); err != nil {
			notices = append(notices, fmt.Sprintf("⚠  Unknown skill: $%s", name))
			continue
		}
		notices = append(notices, fmt.Sprintf("✦ Skill activated: %s", name))
		refresh = true
	}
	return notices, refresh
}

// AutoSkills activates skills whose globs match tool-call paths.
func AutoSkills(cat *skill.Catalog, calls []llm.ToolCall) (notices []string, refresh bool) {
	if cat == nil {
		return nil, false
	}
	var paths []string
	for _, c := range calls {
		paths = append(paths, skill.ExtractToolPaths(c.Name, json.RawMessage(c.Arguments))...)
	}
	if len(paths) == 0 {
		return nil, false
	}
	for _, s := range skill.MatchForAutoActivation(cat.All(), paths, cat.IsActivated) {
		if _, err := cat.Activate(s.Name); err != nil {
			continue
		}
		notices = append(notices, fmt.Sprintf("✦ Skill auto-activated: %s", s.Name))
		refresh = true
	}
	return notices, refresh
}

// OpenHistory builds the Ctrl+R history-search window from navigator entries.
func (o *State) OpenHistory(entries []string, seed string, w, h int) {
	if o == nil {
		return
	}
	hs := composer.NewHistorySearchModel(entries, seed)
	hs.SetSize(w, h)
	o.OpenHistorySearch(hs)
}

// ReplaceSkillsIfOpen rebuilds the skill picker when it is already showing.
func (o *State) ReplaceSkillsIfOpen(catalog *skill.Catalog, w, h int) {
	if o == nil || catalog == nil || !o.Showing(Skills) {
		return
	}
	o.ReplaceSkills(ReplaceSkills(catalog.All(), catalog.Activated(), w, h))
}
