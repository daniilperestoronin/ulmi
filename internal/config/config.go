// Package config defines the configuration structures and loading logic for ulmi.
package config

import "strings"

// Config is the top-level configuration structure.
type Config struct {
	// Model is the default model in "provider/name" format (e.g. "anthropic/claude-sonnet-4-5").
	Model string `yaml:"model,omitempty"`

	// Providers holds per-provider settings keyed by provider ID.
	Providers map[string]ProviderConfig `yaml:"providers,omitempty"`

	// Models holds per-model overrides keyed by "provider/name".
	Models map[string]ModelConfig `yaml:"models,omitempty"`

	// ModelGroups defines named groups of models.
	ModelGroups map[string]ModelGroupConfig `yaml:"model_groups,omitempty"`

	// Agents holds per-agent configuration and agents.max_depth.
	Agents AgentsConfig `yaml:"agents,omitempty"`

	// Permissions holds the global permission policy.
	Permissions PermissionsConfig `yaml:"permissions,omitempty"`

	// MCP holds the MCP server configurations keyed by server name.
	MCP map[string]MCPServerConfig `yaml:"mcp,omitempty"`

	// TUI holds the terminal UI settings.
	TUI TUIConfig `yaml:"tui,omitempty"`

	// Sessions holds the session storage settings.
	Sessions SessionsConfig `yaml:"sessions,omitempty"`

	// Snapshots holds the undo/redo snapshot backend settings.
	Snapshots SnapshotsConfig `yaml:"snapshots,omitempty"`

	// Sharing holds the sharing feature settings.
	Sharing SharingConfig `yaml:"sharing,omitempty"`

	// Mentions holds @-mention file/directory autocomplete settings.
	Mentions MentionsConfig `yaml:"mentions,omitempty"`

	// Logging holds the structured logging settings.
	Logging LogConfig `yaml:"logging,omitempty"`

	// TaskPermissions controls which sub-agents parent agents may invoke.
	TaskPermissions TaskPermissionsConfig `yaml:"task_permissions,omitempty"`

	// Web holds webfetch / websearch tool settings.
	Web WebConfig `yaml:"web,omitempty"`

	// LLM holds provider-agnostic LLM request settings such as prompt caching.
	LLM LLMConfig `yaml:"llm,omitempty"`

	// Shell is the login-shell path used for TUI labels (e.g. /bin/zsh).
	// When empty after YAML merge, Load fills it from $SHELL.
	Shell string `yaml:"shell,omitempty"`
}

// LLMConfig holds shared LLM request settings.
type LLMConfig struct {
	Cache CacheConfig `yaml:"cache,omitempty"`
}

// CacheConfig controls prompt caching. Omitted enabled defaults to true.
type CacheConfig struct {
	// Enabled turns prompt caching on. Nil means enabled.
	Enabled *bool `yaml:"enabled,omitempty"`
	// TTL is the cache lifetime: 5m or 1h (default).
	TTL string `yaml:"ttl,omitempty"`
	// MinTokens is the minimum prefix size before a breakpoint is placed.
	MinTokens int `yaml:"min_tokens,omitempty"`
	// Key is an optional OpenAI prompt_cache_key.
	Key string `yaml:"key,omitempty"`
	// Resource is a Gemini cachedContent resource name.
	Resource string `yaml:"resource,omitempty"`
}

// WebConfig holds settings for native web tools.
type WebConfig struct {
	Search WebSearchConfig `yaml:"search,omitempty"`
	Fetch  WebFetchConfig  `yaml:"fetch,omitempty"`
}

// WebSearchConfig configures the websearch tool (Exa hosted MCP).
type WebSearchConfig struct {
	// Enabled registers the websearch tool when true (default true).
	// Use a pointer so omitted YAML keeps the built-in default.
	Enabled *bool `yaml:"enabled,omitempty"`
	// APIKey is an optional Exa API key. When empty after YAML merge,
	// Load fills it from $EXA_API_KEY.
	APIKey string `yaml:"api_key,omitempty"`
	// Endpoint overrides the Exa MCP URL (tests only).
	Endpoint string `yaml:"endpoint,omitempty"`
}

// WebSearchEnabled reports whether websearch should be registered.
func (c WebSearchConfig) WebSearchEnabled() bool {
	if c.Enabled == nil {
		return true
	}
	return *c.Enabled
}

// WebFetchConfig configures the webfetch tool.
type WebFetchConfig struct {
	// MaxBytes caps response body size (default 5 MiB).
	MaxBytes int64 `yaml:"max_bytes,omitempty"`
	// TimeoutSeconds is the default request timeout (default 30).
	TimeoutSeconds int `yaml:"timeout_seconds,omitempty"`
}

// ProviderConfig holds settings for a single LLM provider.
type ProviderConfig struct {
	APIKey  string      `yaml:"api_key,omitempty"`
	BaseURL string      `yaml:"base_url,omitempty"`
	Cache   CacheConfig `yaml:"cache,omitempty"`
}

// ModelConfig holds per-model overrides.
type ModelConfig struct {
	MaxTokens      int     `yaml:"max_tokens,omitempty"`
	Temperature    float64 `yaml:"temperature,omitempty"`
	ContextWindow  int     `yaml:"context_window,omitempty"`
	ThinkingBudget int     `yaml:"thinking_budget,omitempty"`
	// Prices are USD per 1M tokens; 0 means "use catalog / unset".
	InputPrice      float64 `yaml:"input_price,omitempty"`
	OutputPrice     float64 `yaml:"output_price,omitempty"`
	CacheReadPrice  float64 `yaml:"cache_read_price,omitempty"`
	CacheWritePrice float64 `yaml:"cache_write_price,omitempty"`
}

// ModelGroupConfig defines a named group of models.
type ModelGroupConfig struct {
	Description string   `yaml:"description,omitempty"`
	Models      []string `yaml:"models,omitempty"`
}

// AgentConfig holds per-agent settings.
type AgentConfig struct {
	Model            string            `yaml:"model,omitempty"`
	ModelGroup       string            `yaml:"model_group,omitempty"`
	SystemPromptFile string            `yaml:"system_prompt_file,omitempty"`
	Tools            map[string]string `yaml:"tools,omitempty"`
	Cache            CacheConfig       `yaml:"cache,omitempty"`
}

// DefaultAgentsMaxDepth is the default task-tool nesting limit when
// agents.max_depth is unset or non-positive.
const DefaultAgentsMaxDepth = 3

// AgentsConfig is the `agents:` YAML block: named profiles plus settings.
// Reserved keys (not profile names): max_depth, token_budget, max_threads, cheap_model.
type AgentsConfig struct {
	MaxDepth    int
	TokenBudget int // per-job token budget; 0 = unlimited (auto-abort when exceeded)
	MaxThreads  int // max concurrent batch workers; 0 = use caller default
	// CheapModel is the default model for grunt sub-agents
	// (explore, verifier, bash-runner, lsp-explore).
	CheapModel string
	Named      map[string]AgentConfig
}

// Get returns a named agent profile.
func (a AgentsConfig) Get(name string) (AgentConfig, bool) {
	if a.Named == nil {
		return AgentConfig{}, false
	}
	c, ok := a.Named[name]
	return c, ok
}

// Len returns the number of named agent profiles.
func (a AgentsConfig) Len() int {
	return len(a.Named)
}

// EffectiveMaxDepth returns agents.max_depth or DefaultAgentsMaxDepth.
func (a AgentsConfig) EffectiveMaxDepth() int {
	if a.MaxDepth <= 0 {
		return DefaultAgentsMaxDepth
	}
	return a.MaxDepth
}

// AgentsMaxDepth returns the configured nesting limit (default 3).
func (c *Config) AgentsMaxDepth() int {
	if c == nil {
		return DefaultAgentsMaxDepth
	}
	return c.Agents.EffectiveMaxDepth()
}

// AgentsTokenBudget returns the per-job token budget (0 = unlimited).
func (c *Config) AgentsTokenBudget() int {
	if c == nil {
		return 0
	}
	if c.Agents.TokenBudget < 0 {
		return 0
	}
	return c.Agents.TokenBudget
}

// AgentsMaxThreads returns the batch concurrency cap (0 = unset).
func (c *Config) AgentsMaxThreads() int {
	if c == nil {
		return 0
	}
	if c.Agents.MaxThreads < 0 {
		return 0
	}
	return c.Agents.MaxThreads
}

// PermissionsConfig holds the global permission policy.
type PermissionsConfig struct {
	// Edit is the category default for file-mutating tools
	// (write, edit, delete, patch) when not listed under Tools.
	Edit string `yaml:"edit,omitempty"`
	// Bash is the category default for the bash tool when not listed under Tools.
	Bash string `yaml:"bash,omitempty"`
	// Tools holds per-tool levels (allow|ask|deny), keyed by tool name.
	// Takes precedence over Edit/Bash category defaults for matching tools.
	Tools map[string]string `yaml:"tools,omitempty"`
	Rules []PermissionRule  `yaml:"rules,omitempty"`
	// Preset is the approval baseline: manual | accept_edits | dont_ask.
	Preset string `yaml:"preset,omitempty"`
	// DefaultMode is the session mode for new TUI sessions: build | plan | ask.
	// Legacy value "agent" is accepted as an alias for "build".
	DefaultMode string `yaml:"default_mode,omitempty"`
}

// PermissionRule is a single pattern-based permission rule.
type PermissionRule struct {
	Pattern string `yaml:"pattern"`
	// Edit applies to file-mutating tools (write/edit/delete/patch) when the
	// pattern matches.
	Edit string `yaml:"edit,omitempty"`
	// Bash applies to the bash tool when the pattern matches.
	Bash string `yaml:"bash,omitempty"`
	// Tools holds per-tool levels for this rule (allow|ask|deny).
	// Takes precedence over Edit/Bash for the listed tools.
	Tools map[string]string `yaml:"tools,omitempty"`
}

// TaskPermissionRule controls which sub-agents a parent may invoke.
type TaskPermissionRule struct {
	Pattern string `yaml:"pattern"`
	Allow   bool   `yaml:"allow"`
}

// TaskPermissionsConfig holds task-tool delegation rules.
type TaskPermissionsConfig struct {
	Rules []TaskPermissionRule `yaml:"rules,omitempty"`
}

// MCPServerConfig holds the configuration for a single MCP server.
type MCPServerConfig struct {
	// Type is the transport: local/stdio, remote/http, sse, or streamable-http.
	// See docs/mcp.md for the canonical type names.
	Type        string            `yaml:"type"`
	Command     []string          `yaml:"command,omitempty"`
	Enabled     bool              `yaml:"enabled"`
	Environment map[string]string `yaml:"environment,omitempty"`
	URL         string            `yaml:"url,omitempty"`
	Headers     map[string]string `yaml:"headers,omitempty"`

	// AllowTools is an explicit whitelist of tool names to register.
	// When set, only these tools are available; all others are ignored.
	// Takes priority over BlockTools if both are specified.
	AllowTools []string `yaml:"allow_tools,omitempty"`

	// BlockTools is a blacklist of tool names to exclude.
	// When set (and AllowTools is empty), all discovered tools EXCEPT
	// these are registered.
	BlockTools []string `yaml:"block_tools,omitempty"`

	// Permissions maps short MCP tool names → allow|ask|deny for this server.
	// Example: create_issue: ask  →  mcp__github__create_issue
	// The key "*" sets the default for every tool from this server.
	Permissions map[string]string `yaml:"permissions,omitempty"`
}

// FileOpenerConfig holds settings for opening workspace files in an external
// editor from the TUI (click "open in editor" on a file card or press the open-file hotkey).
type FileOpenerConfig struct {
	// Command is an optional shell command template ({file}, {cwd}, {line} placeholders).
	// When empty, Editor (or vi) is used.
	Command string `yaml:"command,omitempty"`
	// Editor is the binary or command used when Command is empty.
	// When empty after YAML merge, Load fills it from $EDITOR, then $VISUAL.
	Editor string `yaml:"editor,omitempty"`
}

// TUIConfig holds terminal UI settings.
type TUIConfig struct {
	Theme     string            `yaml:"theme,omitempty"`
	LeaderKey string            `yaml:"leader_key,omitempty"`
	Keybinds  map[string]string `yaml:"keybinds,omitempty"`

	// ShowThinking controls whether reasoning/thinking token blocks are
	// displayed in the chat. Pointer so that explicit `false` survives
	// the merge chain (plain bool zero-value is indistinguishable from "not set").
	// Default: true.
	ShowThinking *bool `yaml:"show_thinking,omitempty"`

	// ToolOutput controls how tool result bodies are rendered in the chat.
	// "compact" (default) shows a short preview with expand-on-demand;
	// "full" shows complete tool output. Errors are always expanded.
	// Toggle at runtime with /tool-output. Empty string means compact.
	ToolOutput string `yaml:"tool_output,omitempty"`

	// PrintHistoryOnExit prints the in-TUI chat transcript to the terminal
	// after leaving the alternate screen. The resume command is always
	// printed on exit regardless of this flag. Pointer so that explicit
	// `false` survives the merge chain. Default: true.
	PrintHistoryOnExit *bool `yaml:"print_history_on_exit,omitempty"`

	// StatusDirDepth controls how many trailing path segments are shown in the
	// working-directory display in the status bar. When the full path has more
	// segments than this value the excess leading segments are replaced with
	// "…". Set to 0 to use the default (4).
	StatusDirDepth int `yaml:"status_dir_depth,omitempty"`

	// FileOpener configures how file cards open in an external editor.
	FileOpener FileOpenerConfig `yaml:"file_opener,omitempty"`

	// ShellMode configures the "!" shell-mode prefix in the TUI input.
	ShellMode ShellModeConfig `yaml:"shell_mode,omitempty"`

	// PromptHistory configures composer ↑/↓ / Ctrl+R recall persistence.
	PromptHistory PromptHistoryConfig `yaml:"prompt_history,omitempty"`
}

// PromptHistoryConfig holds settings for composer prompt recall.
type PromptHistoryConfig struct {
	// Enabled controls whether prompts are persisted and recalled.
	// Default: true.
	Enabled *bool `yaml:"enabled,omitempty"`

	// Storage selects the backend: "sqlite" (default).
	Storage string `yaml:"storage,omitempty"`

	// Path overrides the default database path.
	// Default: ~/.local/share/ulmi/prompt-history.db
	Path string `yaml:"path,omitempty"`

	// MaxEntries caps retained history (oldest trimmed). Default: 1000.
	// Set to 0 to disable trimming.
	MaxEntries int `yaml:"max_entries,omitempty"`
}

// IsEnabled returns the effective prompt_history.enabled value (default true).
func (c PromptHistoryConfig) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// MaxEntriesOrDefault returns max_entries, defaulting to 1000 when unset.
func (c PromptHistoryConfig) MaxEntriesOrDefault() int {
	if c.MaxEntries <= 0 {
		return 1000
	}
	return c.MaxEntries
}

// ShellModeConfig holds settings for the "!" shell-mode prefix.
type ShellModeConfig struct {
	// Enabled controls whether "!" at the start of input runs a shell command.
	// Default: true.
	Enabled *bool `yaml:"enabled,omitempty"`

	// RespondToOutput triggers an LLM response after a "!" command completes.
	// Default: false.
	RespondToOutput *bool `yaml:"respond_to_output,omitempty"`

	// MaxOutputLines truncates shell output before it is stored in LLM history.
	// Default: 150. Set to 0 to disable truncation.
	MaxOutputLines int `yaml:"max_output_lines,omitempty"`
}

// IsEnabled returns the effective shell_mode.enabled value (default true).
func (c ShellModeConfig) IsEnabled() bool {
	return c.Enabled == nil || *c.Enabled
}

// ShouldRespondToOutput returns the effective respond_to_output value (default false).
func (c ShellModeConfig) ShouldRespondToOutput() bool {
	return c.RespondToOutput != nil && *c.RespondToOutput
}

// MaxOutputLinesOrDefault returns the effective max_output_lines (default 150).
func (c ShellModeConfig) MaxOutputLinesOrDefault() int {
	if c.MaxOutputLines <= 0 {
		return 150
	}
	return c.MaxOutputLines
}

// IsShowThinking returns the effective show_thinking value (defaults to true).
func (c TUIConfig) IsShowThinking() bool {
	return c.ShowThinking == nil || *c.ShowThinking
}

// IsToolOutputCompact reports whether tool result bodies should be truncated
// in the chat. Defaults to true (compact). Only "full" disables compact mode.
func (c TUIConfig) IsToolOutputCompact() bool {
	return c.ToolOutput == "" || strings.EqualFold(c.ToolOutput, "compact")
}

// IsPrintHistoryOnExit returns the effective print_history_on_exit value
// (defaults to true).
func (c TUIConfig) IsPrintHistoryOnExit() bool {
	return c.PrintHistoryOnExit == nil || *c.PrintHistoryOnExit
}

// SessionsConfig holds session persistence settings.
type SessionsConfig struct {
	// Storage is the backend type: "sqlite" or "json".
	Storage           string `yaml:"storage,omitempty"`
	Path              string `yaml:"path,omitempty"`
	AutoCompactTokens int    `yaml:"auto_compact_tokens,omitempty"`
}

// SnapshotsConfig holds the undo/redo snapshot backend settings.
type SnapshotsConfig struct {
	// Backend selects the storage implementation: "cas" (default) or "shadowgit".
	Backend string `yaml:"backend,omitempty"`
	// Path overrides the default snapshot storage directory.
	// Default: ~/.cache/ulmi/snapshots/
	Path string `yaml:"path,omitempty"`
	// MaxFileSize is the maximum file size (bytes) that will be snapshotted.
	// Files larger than this limit are skipped with a warning.
	// Default: 10 MiB (10485760 bytes).
	MaxFileSize int64 `yaml:"max_file_size,omitempty"`
	// AllowOutsideWorkspace permits snapshotting files outside the working directory.
	// Default: false (files outside cwd are rejected for safety).
	AllowOutsideWorkspace bool `yaml:"allow_outside_workspace,omitempty"`
	// RetentionDays controls how long orphaned snapshot directories are kept.
	// Default: 30.
	RetentionDays int `yaml:"retention_days,omitempty"`
}

// SharingConfig holds session sharing settings.
type SharingConfig struct {
	Enabled bool `yaml:"enabled,omitempty"`
}

// LogConfig holds the structured logging settings.
type LogConfig struct {
	// Level is the minimum log level to emit: debug, info, warn, error.
	// Default: info.
	Level string `yaml:"level,omitempty"`

	// Dir is the directory where log files are written.
	// Default: $XDG_STATE_HOME/ulmi/log, or ~/.local/state/ulmi/log.
	// If that directory does not exist and ~/.config/ulmi/log does, the
	// legacy config path is used until the files are moved.
	Dir string `yaml:"dir,omitempty"`

	// MaxSizeMB is the maximum total size (megabytes) of all log files in Dir.
	// The oldest files are removed automatically to stay within this limit.
	// Default: 50.
	MaxSizeMB int `yaml:"max_size_mb,omitempty"`

	// MaxAgeDays is the maximum age (days) of a log file.
	// Files older than this are removed on startup and on each daily rotation.
	// Default: 7.
	MaxAgeDays int `yaml:"max_age_days,omitempty"`

	// LogPrompts, when true, includes truncated user-message and response
	// previews on DEBUG records. Default: false (shape only, no prompt body).
	LogPrompts *bool `yaml:"log_prompts,omitempty"`
}

// LogPromptsEnabled reports whether DEBUG logs may include prompt/response
// previews. Defaults to false when the field is unset.
func (c LogConfig) LogPromptsEnabled() bool {
	return c.LogPrompts != nil && *c.LogPrompts
}

// MentionsConfig holds settings for the @-mention file/directory feature.
type MentionsConfig struct {
	// MaxFileSize is the maximum file size in bytes to read when resolving a
	// file mention. Files larger than this are truncated with a notice.
	// Default: 102400 (100 KB).
	MaxFileSize int64 `yaml:"max_file_size,omitempty"`

	// RefreshInterval is how often (in seconds) the file index is rebuilt in
	// the background to pick up newly created files.
	// Default: 30.
	RefreshInterval int `yaml:"refresh_interval,omitempty"`
}
