package config

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// UnmarshalYAML decodes named agent profiles and reserved settings keys.
func (a *AgentsConfig) UnmarshalYAML(value *yaml.Node) error {
	if value == nil || value.Tag == "!!null" {
		return nil
	}
	if value.Kind != yaml.MappingNode {
		return fmt.Errorf("agents: expected a mapping")
	}
	raw := make(map[string]yaml.Node, len(value.Content)/2)
	for i := 0; i+1 < len(value.Content); i += 2 {
		var key string
		if err := value.Content[i].Decode(&key); err != nil {
			return fmt.Errorf("agents: decode key: %w", err)
		}
		raw[key] = *value.Content[i+1]
	}
	a.Named = make(map[string]AgentConfig, len(raw))
	for k, node := range raw {
		switch k {
		case "max_depth":
			if err := node.Decode(&a.MaxDepth); err != nil {
				return fmt.Errorf("agents.max_depth: %w", err)
			}
		case "token_budget":
			if err := node.Decode(&a.TokenBudget); err != nil {
				return fmt.Errorf("agents.token_budget: %w", err)
			}
		case "max_threads":
			if err := node.Decode(&a.MaxThreads); err != nil {
				return fmt.Errorf("agents.max_threads: %w", err)
			}
		case "cheap_model":
			if err := node.Decode(&a.CheapModel); err != nil {
				return fmt.Errorf("agents.cheap_model: %w", err)
			}
		default:
			var ac AgentConfig
			if err := node.Decode(&ac); err != nil {
				return fmt.Errorf("agents.%s: %w", k, err)
			}
			a.Named[k] = ac
		}
	}
	return nil
}

// MarshalYAML encodes profiles and reserved settings under the agents: key.
// The any return type is the yaml.v3 Marshaler contract, not an open API.
func (a AgentsConfig) MarshalYAML() (any, error) {
	out := make(map[string]any, len(a.Named)+4)
	if a.MaxDepth > 0 {
		out["max_depth"] = a.MaxDepth
	}
	if a.TokenBudget > 0 {
		out["token_budget"] = a.TokenBudget
	}
	if a.MaxThreads > 0 {
		out["max_threads"] = a.MaxThreads
	}
	if a.CheapModel != "" {
		out["cheap_model"] = a.CheapModel
	}
	for k, v := range a.Named {
		out[k] = v
	}
	return out, nil
}
