package proj

import (
	"fmt"

	"github.com/daniilperestoronin/ulmi/internal/llm"
)

// ModelSwitch is a concrete or group model change for the TUI.
type ModelSwitch struct {
	Model    string
	Group    string
	Status   string
	Provider llm.Provider
	Notice   string
	OK       bool
}

// SelectModel resolves a picker or /model argument. Same-id and nil registry
// return a zero value with OK false and an empty notice (no-op).
func SelectModel(reg *llm.Registry, current, id string) ModelSwitch {
	if id == current || reg == nil {
		return ModelSwitch{}
	}
	if reg.IsGroup(id) {
		return selectGroup(reg, id)
	}
	provider, err := reg.ProviderFor(id)
	if err != nil {
		return ModelSwitch{Notice: fmt.Sprintf("⚠  Cannot switch model: %v", err)}
	}
	return ModelSwitch{
		Model:    id,
		Status:   id,
		Provider: provider,
		Notice:   fmt.Sprintf("✦ Switched to %s", id),
		OK:       true,
	}
}

func selectGroup(reg *llm.Registry, groupID string) ModelSwitch {
	resolved, ok := reg.ResolveModel(groupID)
	if !ok {
		return ModelSwitch{Notice: fmt.Sprintf("⚠  Group %q has no models configured", groupID)}
	}
	provider, err := reg.ProviderFor(resolved)
	if err != nil {
		return ModelSwitch{Notice: fmt.Sprintf("⚠  Cannot resolve group %q: %v", groupID, err)}
	}
	return ModelSwitch{
		Model:    resolved,
		Group:    groupID,
		Status:   fmt.Sprintf("[%s] %s", groupID, resolved),
		Provider: provider,
		Notice:   fmt.Sprintf("✦ Switched to group %q → %s", groupID, resolved),
		OK:       true,
	}
}

// GroupFallback picks the next model in an active group after a stream error.
func GroupFallback(reg *llm.Registry, groupID, current string, origErr error) ModelSwitch {
	if groupID == "" || reg == nil {
		return ModelSwitch{}
	}
	group, ok := reg.GroupFor(groupID)
	if !ok || len(group.Models) == 0 {
		return ModelSwitch{}
	}
	for _, nextModel := range NextGroupModels(group.Models, current) {
		provider, err := reg.ProviderFor(nextModel)
		if err != nil {
			continue
		}
		return ModelSwitch{
			Model:    nextModel,
			Group:    groupID,
			Status:   fmt.Sprintf("[%s] %s", groupID, nextModel),
			Provider: provider,
			Notice:   fmt.Sprintf("⚠  %v  →  retrying with %s", origErr, nextModel),
			OK:       true,
		}
	}
	return ModelSwitch{}
}

// LoadedSessionModel applies a persisted session's model when it differs.
func LoadedSessionModel(reg *llm.Registry, current, sessModel string) ModelSwitch {
	if sessModel == "" || sessModel == current || reg == nil {
		return ModelSwitch{}
	}
	provider, err := reg.ProviderFor(sessModel)
	if err != nil {
		return ModelSwitch{}
	}
	return ModelSwitch{Model: sessModel, Status: sessModel, Provider: provider, OK: true}
}
