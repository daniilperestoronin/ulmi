package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// DefaultConfigTemplate is the starter configuration template written by
// WriteDefaultConfig, EnsureGlobalConfig, and the `ulmi config init` command.
// Models listed under models: are the only entries shown in the model picker.
const DefaultConfigTemplate = `# ulmi.yaml — project configuration
# See https://github.com/daniilperestoronin/ulmi for full reference.

# Default model (format: provider/model)
model: ollama/qwen3-coder

# Selectable models for the TUI picker (/models).
# Keys are provider/model IDs; values may override max_tokens, temperature, etc.
models:
  ollama/qwen3-coder: {}
  ollama/qwen3: {}

# Providers — add API keys for the providers you want to use.
providers:
  ollama:
    base_url: http://localhost:11434

  # anthropic:
  #   api_key: ${ANTHROPIC_API_KEY}

  # openai:
  #   api_key: ${OPENAI_API_KEY}

  # gemini:
  #   api_key: ${GOOGLE_API_KEY}

# Prompt caching (Anthropic breakpoints, OpenAI prompt_cache_key, Gemini implicit).
# llm:
#   cache:
#     enabled: true
#     ttl: 1h        # 5m or 1h (default 1h)
#     min_tokens: 0

# Grunt sub-agents (explore / verifier / bash-runner / lsp-explore) use this
# model when they have no per-agent model of their own.
# agents:
#   cheap_model: openai/gpt-4.1-mini

  # OpenAI-compatible example (any key + base_url):
  # openrouter:
  #   api_key: ${OPENROUTER_API_KEY}
  #   base_url: https://openrouter.ai/api/v1

# Permissions — per-tool levels (allow | ask | deny).
# Category fallbacks: edit → write/edit/delete/patch; bash → bash.
permissions:
  edit: ask
  bash: ask
  tools:
    read: allow
    glob: allow
    grep: allow
    list: allow
    write: ask
    edit: ask
    delete: ask
    patch: ask
    bash: ask
    webfetch: ask
    websearch: ask
    question: allow
    task: allow

# Web tools (webfetch / websearch via Exa). Optional.
# web:
#   search:
#     enabled: true
#     api_key: ${EXA_API_KEY}
#   fetch:
#     max_bytes: 5242880
#     timeout_seconds: 30

# TUI settings
tui:
  theme: catppuccin-mocha
  show_thinking: true
  tool_output: compact       # compact | full — tool result bodies in chat (default: compact)
  print_history_on_exit: true  # dump chat to terminal scrollback on quit (resume hint always printed)
  # status_dir_depth: 4    # trailing path segments shown in the status bar (default: 4)

# Logging settings
# logging:
#   level: info              # debug | info | warn | error
#   dir: ~/.local/state/ulmi/log
#   max_size_mb: 50          # max total size of the log directory in MB
#   max_age_days: 7          # remove log files older than this many days
#   log_prompts: false       # DEBUG: include truncated prompt/response bodies
`

// WriteDefaultConfig writes the starter configuration template to path.
// It does not overwrite an existing file; callers are responsible for
// checking whether the target already exists.
func WriteDefaultConfig(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	return os.WriteFile(path, []byte(DefaultConfigTemplate), 0o600)
}

// EnsureGlobalConfig writes the starter config to the default global path
// (~/.config/ulmi/config.yaml) when that file does not exist.
// It never overwrites an existing file. Returns whether a file was created.
func EnsureGlobalConfig() (created bool, path string, err error) {
	path, err = defaultGlobalConfigPath()
	if err != nil {
		return false, "", err
	}
	_, statErr := os.Stat(path)
	if statErr == nil {
		return false, path, nil
	}
	if !os.IsNotExist(statErr) {
		return false, path, fmt.Errorf("stat global config: %w", statErr)
	}
	if err := WriteDefaultConfig(path); err != nil {
		return false, path, fmt.Errorf("write global config: %w", err)
	}
	return true, path, nil
}
