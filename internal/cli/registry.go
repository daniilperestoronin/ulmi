package cli

import (
	"log/slog"
	"strings"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/llm/providers/anthropic"
	"github.com/daniilperestoronin/ulmi/internal/llm/providers/gemini"
	"github.com/daniilperestoronin/ulmi/internal/llm/providers/ollama"
	"github.com/daniilperestoronin/ulmi/internal/llm/providers/openai"
)

// buildRegistry creates an llm.Registry populated with providers from cfg.
// Each provider is wrapped with logging (outermost) and retry (innermost)
// so one log entry covers all retry attempts for a single request.
// The model catalog lists only models declared in configuration.
func buildRegistry(cfg *config.Config) *llm.Registry {
	reg := llm.NewRegistry()
	logPrompts := cfg.Logging.LogPromptsEnabled()
	logged := func(p llm.Provider) llm.Provider {
		return llm.WithLogging(llm.NewRetryProvider(p), logPrompts)
	}

	// Ollama (always registered; no API key required)
	ollamaURL := ""
	if p, ok := cfg.Providers["ollama"]; ok {
		ollamaURL = p.BaseURL
	}
	reg.Register(logged(ollama.New(ollamaURL)))

	if p, ok := cfg.Providers["openai"]; ok {
		reg.Register(logged(openai.New(p.BaseURL, p.APIKey)))
	}

	if p, ok := cfg.Providers["anthropic"]; ok {
		reg.Register(logged(anthropic.New(p.BaseURL, p.APIKey)))
	}

	if p, ok := cfg.Providers["gemini"]; ok {
		reg.Register(logged(gemini.New(p.BaseURL, p.APIKey)))
	}

	// Any non-native provider key with base_url → OpenAI-compatible client.
	for id, p := range cfg.Providers {
		if config.IsNativeProvider(id) {
			continue
		}
		if p.BaseURL == "" {
			slog.Warn("openai-compatible provider missing base_url", "provider", id)
			continue
		}
		reg.Register(logged(openai.New(
			p.BaseURL,
			p.APIKey,
			openai.WithProviderID(id),
		)))
	}

	registerModelGroups(reg, cfg)
	registerConfigModels(reg, cfg)

	return reg
}

func registerModelGroups(reg *llm.Registry, cfg *config.Config) {
	for name, gc := range cfg.ModelGroups {
		if len(gc.Models) == 0 {
			slog.Warn("model_group has no models", "group", name)
			continue
		}
		reg.RegisterGroup(llm.Group{
			Name:        name,
			Description: gc.Description,
			Models:      gc.Models,
		})
	}
}

// registerConfigModels populates the selectable catalog from configuration:
// cfg.Model, keys of cfg.Models, and every ID listed in model_groups.
func registerConfigModels(reg *llm.Registry, cfg *config.Config) {
	seen := make(map[string]bool)
	if cfg.Model != "" && !reg.IsGroup(cfg.Model) {
		seen[cfg.Model] = true
	}
	for _, gc := range cfg.ModelGroups {
		for _, modelID := range gc.Models {
			seen[modelID] = true
		}
	}
	for modelID := range cfg.Models {
		seen[modelID] = true
	}
	for modelID := range seen {
		parts := strings.SplitN(modelID, "/", 2)
		if len(parts) != 2 {
			continue
		}
		info := llm.ModelInfo{
			ID:       modelID,
			Provider: parts[0],
			Name:     parts[1],
		}
		if mc, ok := cfg.Models[modelID]; ok {
			info.MaxOutput = mc.MaxTokens
			info.ContextWindow = mc.ContextWindow
			info.Temperature = mc.Temperature
			info.ThinkingBudget = mc.ThinkingBudget
			info.InputPrice = mc.InputPrice
			info.OutputPrice = mc.OutputPrice
			info.CacheReadPrice = mc.CacheReadPrice
			info.CacheWritePrice = mc.CacheWritePrice
		}
		reg.RegisterModel(info)
	}
}
