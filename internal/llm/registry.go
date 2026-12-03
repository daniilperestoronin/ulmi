package llm

import (
	"errors"
	"fmt"
	"strings"
	"sync"
)

// ErrUnknownProvider is returned by Registry.ProviderFor when no provider is
// registered for the model ID's provider segment.
var ErrUnknownProvider = errors.New("unknown provider")

// Registry manages the set of active providers and the model catalog.
type Registry struct {
	mu        sync.RWMutex
	providers map[string]Provider  // keyed by provider ID
	catalog   map[string]ModelInfo // keyed by "provider/model"
	groups    map[string]Group     // keyed by group name
}

// NewRegistry creates an empty registry. The model catalog is populated from
// configuration via RegisterModel; builtinCatalog is metadata-only.
func NewRegistry() *Registry {
	return &Registry{
		providers: make(map[string]Provider),
		catalog:   make(map[string]ModelInfo),
	}
}

// Register adds a provider to the registry. If a provider with the same ID
// already exists it is replaced. Provider discovery lists are not merged into the
// catalog — the picker lists only models registered from configuration.
func (r *Registry) Register(p Provider) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.providers[p.ID()] = p
}

// RegisterModel adds a single model to the catalog. Config overrides from the
// same call are merged into an existing entry so per-model settings apply.
// When the ID is new and known in builtinCatalog, missing metadata (pricing,
// context, tool support) is filled from there first.
func (r *Registry) RegisterModel(m ModelInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.catalog[m.ID]; ok {
		r.catalog[m.ID] = mergeModelInfo(existing, m)
		return
	}
	if builtin, ok := lookupBuiltin(m.ID); ok {
		tools := builtin.SupportsTools
		m = mergeModelInfo(builtin, m)
		m.SupportsTools = tools
		r.catalog[m.ID] = m
		return
	}
	if m.Provider != "" {
		// Unknown custom models default to tool-capable.
		m.SupportsTools = true
	}
	r.catalog[m.ID] = m
}

// LookupBuiltin returns metadata for a well-known model ID, if present in the
// static builtin catalog. It does not imply the model is selectable.
func LookupBuiltin(id string) (ModelInfo, bool) {
	return lookupBuiltin(id)
}

func lookupBuiltin(id string) (ModelInfo, bool) {
	for _, m := range builtinCatalog {
		if m.ID == id {
			return m, true
		}
	}
	return ModelInfo{}, false
}

func mergeModelInfo(dst, src ModelInfo) ModelInfo {
	if src.ID != "" {
		dst.ID = src.ID
	}
	if src.Provider != "" {
		dst.Provider = src.Provider
	}
	if src.Name != "" {
		dst.Name = src.Name
	}
	if src.MaxOutput != 0 {
		dst.MaxOutput = src.MaxOutput
	}
	if src.ContextWindow != 0 {
		dst.ContextWindow = src.ContextWindow
	}
	if src.Temperature != 0 {
		dst.Temperature = src.Temperature
	}
	if src.ThinkingBudget != 0 {
		dst.ThinkingBudget = src.ThinkingBudget
	}
	if src.InputPrice != 0 {
		dst.InputPrice = src.InputPrice
	}
	if src.OutputPrice != 0 {
		dst.OutputPrice = src.OutputPrice
	}
	if src.CacheReadPrice != 0 {
		dst.CacheReadPrice = src.CacheReadPrice
	}
	if src.CacheWritePrice != 0 {
		dst.CacheWritePrice = src.CacheWritePrice
	}
	return dst
}

// ProviderFor returns the provider responsible for the given model ID.
// Model IDs are in "provider/model" format (e.g. "ollama/qwen3").
// If the separator is absent the whole string is treated as a provider ID.
func (r *Registry) ProviderFor(modelID string) (Provider, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	providerID, _, _ := splitModelID(modelID)
	p, ok := r.providers[providerID]
	if !ok {
		return nil, fmt.Errorf("%w: model %q (provider %q)", ErrUnknownProvider, modelID, providerID)
	}
	return p, nil
}

// ModelInfo returns metadata for the given model ID.
func (r *Registry) ModelInfo(modelID string) (ModelInfo, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.catalog[modelID]
	return m, ok
}

// Models returns all models in the catalog.
func (r *Registry) Models() []ModelInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ModelInfo, 0, len(r.catalog))
	for _, m := range r.catalog {
		out = append(out, m)
	}
	return out
}

// Providers returns all registered provider IDs.
func (r *Registry) Providers() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ids := make([]string, 0, len(r.providers))
	for id := range r.providers {
		ids = append(ids, id)
	}
	return ids
}

// splitModelID splits "provider/model" into ("provider", "model").
// If there is no slash, returns (id, id, false).
func splitModelID(id string) (providerID, modelName string, ok bool) {
	idx := strings.IndexByte(id, '/')
	if idx < 0 {
		return id, id, false
	}
	return id[:idx], id[idx+1:], true
}

// FullModelID returns the canonical "provider/model" ID.
func FullModelID(providerID, modelName string) string {
	return providerID + "/" + modelName
}

// builtinCatalog lists well-known models with pricing and capability metadata.
// Prices are in USD per 1 million tokens as of early 2025.
var builtinCatalog = []ModelInfo{
	// Anthropic models (cache read ≈ 0.1× input, cache write ≈ 1.25× input).
	{
		ID: "anthropic/claude-sonnet-4-5", Provider: "anthropic", Name: "claude-sonnet-4-5",
		ContextWindow: 200000, MaxOutput: 16384, SupportsTools: true,
		InputPrice: 3.0, OutputPrice: 15.0,
		CacheReadPrice: 0.30, CacheWritePrice: 3.75,
	},
	{
		ID: "anthropic/claude-haiku-3-5", Provider: "anthropic", Name: "claude-haiku-3-5",
		ContextWindow: 200000, MaxOutput: 8192, SupportsTools: true,
		InputPrice: 0.25, OutputPrice: 1.25,
		CacheReadPrice: 0.025, CacheWritePrice: 0.3125,
	},
	{
		ID: "anthropic/claude-opus-4", Provider: "anthropic", Name: "claude-opus-4",
		ContextWindow: 200000, MaxOutput: 32000, SupportsTools: true,
		InputPrice: 15.0, OutputPrice: 75.0,
		CacheReadPrice: 1.50, CacheWritePrice: 18.75,
	},
	// OpenAI models (cached input ≈ 0.5× input).
	{
		ID: "openai/gpt-4.1", Provider: "openai", Name: "gpt-4.1",
		ContextWindow: 1000000, MaxOutput: 32768, SupportsTools: true,
		InputPrice: 2.0, OutputPrice: 8.0,
		CacheReadPrice: 0.50,
	},
	{
		ID: "openai/gpt-4.1-mini", Provider: "openai", Name: "gpt-4.1-mini",
		ContextWindow: 1000000, MaxOutput: 16384, SupportsTools: true,
		InputPrice: 0.4, OutputPrice: 1.6,
		CacheReadPrice: 0.10,
	},
	{
		ID: "openai/o3", Provider: "openai", Name: "o3",
		ContextWindow: 200000, MaxOutput: 100000, SupportsTools: true,
		InputPrice: 10.0, OutputPrice: 40.0,
		CacheReadPrice: 2.50,
	},
	{
		ID: "openai/o4-mini", Provider: "openai", Name: "o4-mini",
		ContextWindow: 200000, MaxOutput: 100000, SupportsTools: true,
		InputPrice: 1.1, OutputPrice: 4.4,
		CacheReadPrice: 0.275,
	},
	{
		ID: "gemini/gemini-2.5-pro", Provider: "gemini", Name: "gemini-2.5-pro",
		ContextWindow: 1000000, MaxOutput: 65536, SupportsTools: true,
		InputPrice: 1.25, OutputPrice: 10.0,
	},
	{
		ID: "gemini/gemini-2.5-flash", Provider: "gemini", Name: "gemini-2.5-flash",
		ContextWindow: 1000000, MaxOutput: 65536, SupportsTools: true,
		InputPrice: 0.15, OutputPrice: 0.6,
	},
	// Ollama well-known local models (no cost).
	{
		ID: "ollama/qwen3-coder", Provider: "ollama", Name: "qwen3-coder",
		ContextWindow: 40000, MaxOutput: 8192, SupportsTools: true,
	},
	{
		ID: "ollama/qwen3", Provider: "ollama", Name: "qwen3",
		ContextWindow: 32768, MaxOutput: 8192, SupportsTools: true,
	},
	{
		ID: "ollama/qwen3:0.6b", Provider: "ollama", Name: "qwen3:0.6b",
		ContextWindow: 32768, MaxOutput: 4096, SupportsTools: false,
	},
	{
		ID: "ollama/llama3.1", Provider: "ollama", Name: "llama3.1",
		ContextWindow: 128000, MaxOutput: 8192, SupportsTools: true,
	},
	{
		ID: "ollama/llama3.2", Provider: "ollama", Name: "llama3.2",
		ContextWindow: 128000, MaxOutput: 8192, SupportsTools: true,
	},
	{
		ID: "ollama/mistral", Provider: "ollama", Name: "mistral",
		ContextWindow: 32768, MaxOutput: 4096, SupportsTools: true,
	},
	{
		ID: "ollama/codestral", Provider: "ollama", Name: "codestral",
		ContextWindow: 32768, MaxOutput: 8192, SupportsTools: false,
	},
	{
		ID: "ollama/deepseek-coder-v2", Provider: "ollama", Name: "deepseek-coder-v2",
		ContextWindow: 163840, MaxOutput: 8192, SupportsTools: true,
	},
	{
		ID: "ollama/gemma3", Provider: "ollama", Name: "gemma3",
		ContextWindow: 32768, MaxOutput: 8192, SupportsTools: false,
	},
	{
		ID: "ollama/gemma3:1b", Provider: "ollama", Name: "gemma3:1b",
		ContextWindow: 32768, MaxOutput: 4096, SupportsTools: false,
	},
	{
		ID: "ollama/phi4", Provider: "ollama", Name: "phi4",
		ContextWindow: 16384, MaxOutput: 4096, SupportsTools: false,
	},
	{
		ID: "ollama/smollm2", Provider: "ollama", Name: "smollm2",
		ContextWindow: 8192, MaxOutput: 2048, SupportsTools: false,
	},
	{
		ID: "ollama/smollm2:135m", Provider: "ollama", Name: "smollm2:135m",
		ContextWindow: 8192, MaxOutput: 2048, SupportsTools: false,
	},
}
