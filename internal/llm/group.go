package llm

import (
	"context"
	"fmt"
	"sort"
)

// Group is a named, ordered collection of model IDs.
//
// When a group is used as the model selection, ulmi tries models in order
// and falls back to the next model on provider error.
//
// Example YAML configuration:
//
//	model_groups:
//	  coding:
//	    description: "Best coding models in priority order"
//	    models:
//	      - anthropic/claude-sonnet-4-5
//	      - openai/gpt-4.1
//	      - ollama/qwen3
type Group struct {
	// Name is the unique group identifier (e.g. "coding").
	Name string
	// Description is a short human-readable summary shown in the model picker.
	Description string
	// Models lists model IDs in priority order (most preferred first).
	// Each entry must be a fully-qualified "provider/model" ID.
	Models []string
}

// RegisterGroup adds (or replaces) a named model group in the registry.
// Groups are displayed alongside individual models in the TUI model picker.
func (r *Registry) RegisterGroup(g Group) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.groups == nil {
		r.groups = make(map[string]Group)
	}
	r.groups[g.Name] = g
}

// GroupFor returns the group registered under name.
// Returns false when name is not a registered group.
func (r *Registry) GroupFor(name string) (Group, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	g, ok := r.groups[name]
	return g, ok
}

// IsGroup reports whether name refers to a registered model group.
func (r *Registry) IsGroup(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.groups[name]
	return ok
}

// Groups returns all registered groups in alphabetical order.
func (r *Registry) Groups() []Group {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Group, 0, len(r.groups))
	for _, g := range r.groups {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ResolveModel resolves nameOrGroup to a concrete model ID.
//
// If name matches a registered group, it returns the first model in that group.
// If name is already a model ID it is returned unchanged.
// Returns ("", false) when the group is registered but has no models.
func (r *Registry) ResolveModel(nameOrGroup string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if g, ok := r.groups[nameOrGroup]; ok {
		if len(g.Models) == 0 {
			return "", false
		}
		return g.Models[0], true
	}
	return nameOrGroup, true
}

// ── Fallback send ─────────────────────────────────────────────────────────────

// GroupSendResult is returned by TrySend and carries the winning model ID.
type GroupSendResult struct {
	// Response is the successful LLM response.
	Response *Response
	// Model is the concrete model ID that produced the response.
	Model string
}

// TrySend attempts to fulfil req by trying each model in group in priority order.
// It returns on the first successful response.
//
// The req.Model field is overwritten for each attempt.
// Returns an error only when every model in the group has failed.
func TrySend(ctx context.Context, reg *Registry, group Group, req *Request) (*GroupSendResult, error) {
	if len(group.Models) == 0 {
		return nil, fmt.Errorf("group %q has no models configured", group.Name)
	}

	var lastErr error
	for _, modelID := range group.Models {
		provider, err := reg.ProviderFor(modelID)
		if err != nil {
			lastErr = fmt.Errorf("model %q: %w", modelID, err)
			continue
		}

		reqCopy := *req
		reqCopy.Model = modelID

		resp, err := provider.Send(ctx, &reqCopy)
		if err != nil {
			lastErr = fmt.Errorf("model %q: %w", modelID, err)
			continue
		}
		return &GroupSendResult{Response: resp, Model: modelID}, nil
	}
	return nil, fmt.Errorf("all models in group %q failed: %w", group.Name, lastErr)
}
