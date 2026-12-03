package config

// mergeInto merges non-zero fields from src into dst.
// Maps are merged key-by-key; scalar values overwrite if non-zero.
func mergeInto(dst, src *Config) { //nolint:cyclop // field-wise overlay of optional YAML sections
	if src.Model != "" {
		dst.Model = src.Model
	}

	// Providers: merge map entries.
	if len(src.Providers) > 0 {
		if dst.Providers == nil {
			dst.Providers = make(map[string]ProviderConfig)
		}
		for k, v := range src.Providers {
			dst.Providers[k] = mergeProviderConfig(dst.Providers[k], v)
		}
	}

	// Models: merge map entries.
	if len(src.Models) > 0 {
		if dst.Models == nil {
			dst.Models = make(map[string]ModelConfig)
		}
		for k, v := range src.Models {
			dst.Models[k] = mergeModelConfig(dst.Models[k], v)
		}
	}

	// ModelGroups: merge map entries.
	if len(src.ModelGroups) > 0 {
		if dst.ModelGroups == nil {
			dst.ModelGroups = make(map[string]ModelGroupConfig)
		}
		for k, v := range src.ModelGroups {
			dst.ModelGroups[k] = v
		}
	}

	// Agents: merge settings and named profiles.
	if src.Agents.MaxDepth > 0 {
		dst.Agents.MaxDepth = src.Agents.MaxDepth
	}
	if src.Agents.TokenBudget > 0 {
		dst.Agents.TokenBudget = src.Agents.TokenBudget
	}
	if src.Agents.MaxThreads > 0 {
		dst.Agents.MaxThreads = src.Agents.MaxThreads
	}
	if src.Agents.CheapModel != "" {
		dst.Agents.CheapModel = src.Agents.CheapModel
	}
	if src.Agents.Len() > 0 {
		if dst.Agents.Named == nil {
			dst.Agents.Named = make(map[string]AgentConfig)
		}
		for k, v := range src.Agents.Named {
			dst.Agents.Named[k] = mergeAgentConfig(dst.Agents.Named[k], v)
		}
	}

	mergePermissions(&dst.Permissions, &src.Permissions)

	// MCP: merge map entries.
	if len(src.MCP) > 0 {
		if dst.MCP == nil {
			dst.MCP = make(map[string]MCPServerConfig)
		}
		for k, v := range src.MCP {
			dst.MCP[k] = v
		}
	}

	if src.Shell != "" {
		dst.Shell = src.Shell
	}

	mergeWeb(&dst.Web, &src.Web)
	mergeTUI(&dst.TUI, &src.TUI)
	mergeSessions(&dst.Sessions, &src.Sessions)

	if src.Sharing.Enabled {
		dst.Sharing.Enabled = true
	}

	mergeLogging(&dst.Logging, &src.Logging)
	dst.LLM.Cache = mergeCacheConfig(dst.LLM.Cache, src.LLM.Cache)
}

func mergeProviderConfig(dst, src ProviderConfig) ProviderConfig {
	if src.APIKey != "" {
		dst.APIKey = src.APIKey
	}
	if src.BaseURL != "" {
		dst.BaseURL = src.BaseURL
	}
	dst.Cache = mergeCacheConfig(dst.Cache, src.Cache)
	return dst
}

func mergeModelConfig(dst, src ModelConfig) ModelConfig {
	if src.MaxTokens != 0 {
		dst.MaxTokens = src.MaxTokens
	}
	if src.Temperature != 0 {
		dst.Temperature = src.Temperature
	}
	if src.ContextWindow != 0 {
		dst.ContextWindow = src.ContextWindow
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

func mergeAgentConfig(dst, src AgentConfig) AgentConfig {
	if src.Model != "" {
		dst.Model = src.Model
	}
	if src.ModelGroup != "" {
		dst.ModelGroup = src.ModelGroup
	}
	if src.SystemPromptFile != "" {
		dst.SystemPromptFile = src.SystemPromptFile
	}
	if len(src.Tools) > 0 {
		if dst.Tools == nil {
			dst.Tools = make(map[string]string)
		}
		for k, v := range src.Tools {
			dst.Tools[k] = v
		}
	}
	dst.Cache = mergeCacheConfig(dst.Cache, src.Cache)
	return dst
}

func mergePermissions(dst, src *PermissionsConfig) {
	if src.Edit != "" {
		dst.Edit = src.Edit
	}
	if src.Bash != "" {
		dst.Bash = src.Bash
	}
	if src.Preset != "" {
		dst.Preset = src.Preset
	}
	if src.DefaultMode != "" {
		dst.DefaultMode = src.DefaultMode
	}
	if len(src.Tools) > 0 {
		if dst.Tools == nil {
			dst.Tools = make(map[string]string, len(src.Tools))
		}
		for k, v := range src.Tools {
			dst.Tools[k] = v
		}
	}
	if len(src.Rules) > 0 {
		dst.Rules = src.Rules
	}
}

func mergeTUI(dst, src *TUIConfig) {
	if src.Theme != "" {
		dst.Theme = src.Theme
	}
	if src.LeaderKey != "" {
		dst.LeaderKey = src.LeaderKey
	}
	if src.ShowThinking != nil {
		dst.ShowThinking = src.ShowThinking
	}
	if src.ToolOutput != "" {
		dst.ToolOutput = src.ToolOutput
	}
	if src.PrintHistoryOnExit != nil {
		dst.PrintHistoryOnExit = src.PrintHistoryOnExit
	}
	if src.StatusDirDepth > 0 {
		dst.StatusDirDepth = src.StatusDirDepth
	}
	if len(src.Keybinds) > 0 {
		if dst.Keybinds == nil {
			dst.Keybinds = make(map[string]string)
		}
		for k, v := range src.Keybinds {
			dst.Keybinds[k] = v
		}
	}
	if src.FileOpener.Command != "" {
		dst.FileOpener.Command = src.FileOpener.Command
	}
	if src.FileOpener.Editor != "" {
		dst.FileOpener.Editor = src.FileOpener.Editor
	}
	mergeShellMode(&dst.ShellMode, &src.ShellMode)
	mergePromptHistory(&dst.PromptHistory, &src.PromptHistory)
}

func mergePromptHistory(dst, src *PromptHistoryConfig) {
	if src.Enabled != nil {
		dst.Enabled = src.Enabled
	}
	if src.Storage != "" {
		dst.Storage = src.Storage
	}
	if src.Path != "" {
		dst.Path = src.Path
	}
	if src.MaxEntries != 0 {
		dst.MaxEntries = src.MaxEntries
	}
}

func mergeShellMode(dst, src *ShellModeConfig) {
	if src.Enabled != nil {
		dst.Enabled = src.Enabled
	}
	if src.RespondToOutput != nil {
		dst.RespondToOutput = src.RespondToOutput
	}
	if src.MaxOutputLines != 0 {
		dst.MaxOutputLines = src.MaxOutputLines
	}
}

func mergeWeb(dst, src *WebConfig) {
	if src.Search.Enabled != nil {
		dst.Search.Enabled = src.Search.Enabled
	}
	if src.Search.APIKey != "" {
		dst.Search.APIKey = src.Search.APIKey
	}
	if src.Search.Endpoint != "" {
		dst.Search.Endpoint = src.Search.Endpoint
	}
	if src.Fetch.MaxBytes != 0 {
		dst.Fetch.MaxBytes = src.Fetch.MaxBytes
	}
	if src.Fetch.TimeoutSeconds != 0 {
		dst.Fetch.TimeoutSeconds = src.Fetch.TimeoutSeconds
	}
}

func mergeSessions(dst, src *SessionsConfig) {
	if src.Storage != "" {
		dst.Storage = src.Storage
	}
	if src.Path != "" {
		dst.Path = src.Path
	}
	if src.AutoCompactTokens != 0 {
		dst.AutoCompactTokens = src.AutoCompactTokens
	}
}

func mergeLogging(dst, src *LogConfig) {
	if src.Level != "" {
		dst.Level = src.Level
	}
	if src.Dir != "" {
		dst.Dir = src.Dir
	}
	if src.MaxSizeMB != 0 {
		dst.MaxSizeMB = src.MaxSizeMB
	}
	if src.MaxAgeDays != 0 {
		dst.MaxAgeDays = src.MaxAgeDays
	}
	if src.LogPrompts != nil {
		dst.LogPrompts = src.LogPrompts
	}
}

// mergeOverrides applies non-zero fields from a CLI-level Config into dst.
func mergeOverrides(dst, src *Config) {
	mergeInto(dst, src)
}

// validate checks required fields and returns descriptive errors.
