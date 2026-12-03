package proj

import (
	"github.com/daniilperestoronin/ulmi/internal/agent"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

// AgentItemFrom maps engine data to a widget DTO.
func AgentItemFrom(d agent.Def) list.AgentItem {
	return list.AgentItem{
		Name:         d.Name,
		Description:  d.Description,
		Mode:         string(d.Mode),
		AllowedTools: d.AllowedTools,
	}
}

// AgentItemsFrom maps engine data to a widget DTO.
func AgentItemsFrom(defs []agent.Def) []list.AgentItem {
	if len(defs) == 0 {
		return nil
	}
	out := make([]list.AgentItem, len(defs))
	for i, d := range defs {
		out[i] = AgentItemFrom(d)
	}
	return out
}

// LookupAgent resolves a profile from a registry, falling back to builtins.
func LookupAgent(reg *agent.Registry, name string) (agent.Def, bool) {
	if reg != nil {
		return reg.Lookup(name)
	}
	return agent.Lookup(name)
}

// AgentSelect is a picker or /mode choice.
type AgentSelect struct {
	Def  agent.Def
	OK   bool
	Same bool
}

// SelectAgent resolves name against the registry. Same is true when name is already active.
func SelectAgent(reg *agent.Registry, current, name string) AgentSelect {
	def, ok := LookupAgent(reg, name)
	if !ok {
		return AgentSelect{}
	}
	return AgentSelect{Def: def, OK: true, Same: name == current}
}

// AgentModelPick is the model/group switch when selecting an agent profile.
type AgentModelPick struct {
	Model    string
	Group    string
	Status   string
	Provider llm.Provider
}

// AgentModelFor resolves an agent def's preferred model or group.
func AgentModelFor(reg *llm.Registry, def agent.Def) (AgentModelPick, bool) {
	if reg == nil {
		return AgentModelPick{}, false
	}
	if def.Model != "" {
		p, err := reg.ProviderFor(def.Model)
		if err != nil {
			return AgentModelPick{}, false
		}
		return AgentModelPick{Model: def.Model, Status: def.Model, Provider: p}, true
	}
	if def.ModelGroup != "" && reg.IsGroup(def.ModelGroup) {
		resolved, ok := reg.ResolveModel(def.ModelGroup)
		if !ok {
			return AgentModelPick{}, false
		}
		p, err := reg.ProviderFor(resolved)
		if err != nil {
			return AgentModelPick{}, false
		}
		return AgentModelPick{
			Model:    resolved,
			Group:    def.ModelGroup,
			Status:   "[" + def.ModelGroup + "] " + resolved,
			Provider: p,
		}, true
	}
	return AgentModelPick{}, false
}
