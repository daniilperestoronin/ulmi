package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"gopkg.in/yaml.v3"
)

// LoadOptions controls how configuration is loaded and merged.
type LoadOptions struct {
	// GlobalConfigPath overrides the default global config location (~/.config/ulmi/config.yaml).
	// Set to "-" to skip the global config.
	GlobalConfigPath string

	// ProjectConfigPath overrides auto-discovery of ulmi.yaml in the working directory.
	// Set to "-" to skip the project config.
	ProjectConfigPath string

	// Overrides contains CLI-level values that take the highest priority.
	// Only non-zero fields are applied.
	Overrides *Config

	// Validate enables strict validation of required fields.
	Validate bool
}

// Load reads and merges configuration from all sources in priority order:
//
//	built-in defaults → global config → project config → CLI overrides
//
// It returns the merged config, a list of warning messages (e.g. unknown fields),
// and any fatal error.
func Load(opts LoadOptions) (*Config, []string, error) {
	cfg := builtinDefaults()
	var warns []string

	// Global config (~/.config/ulmi/config.yaml or explicit path).
	if opts.GlobalConfigPath != "-" {
		path := opts.GlobalConfigPath
		if path == "" {
			var err error
			path, err = defaultGlobalConfigPath()
			if err != nil {
				return nil, nil, err
			}
		}
		w, err := mergeFile(cfg, path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, nil, fmt.Errorf("global config %s: %w", path, err)
		}
		warns = append(warns, w...)
	}

	// Project config (ulmi.yaml in cwd, ULMI_CONFIG env, or explicit path).
	if opts.ProjectConfigPath != "-" {
		path := opts.ProjectConfigPath
		if path == "" {
			path = ProjectConfigPath()
		}
		w, err := mergeFile(cfg, path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, nil, fmt.Errorf("project config %s: %w", path, err)
		}
		warns = append(warns, w...)
	}

	// CLI overrides (highest priority).
	if opts.Overrides != nil {
		mergeOverrides(cfg, opts.Overrides)
	}

	resolveEnv(cfg)

	if opts.Validate {
		if err := validate(cfg); err != nil {
			return nil, warns, err
		}
	}

	return cfg, warns, nil
}

// ProjectConfigPath returns the project configuration selected by ULMI_CONFIG,
// or ulmi.yaml in the working directory when the variable is unset.
func ProjectConfigPath() string {
	if path := os.Getenv("ULMI_CONFIG"); path != "" {
		return path
	}
	return "ulmi.yaml"
}

// builtinDefaults returns a Config pre-populated with safe built-in defaults.
func builtinDefaults() *Config {
	showThinking := true
	printHistoryOnExit := true
	return &Config{
		Model: "ollama/qwen3-coder",
		Permissions: PermissionsConfig{
			Edit: "ask",
			Bash: "ask",
			Tools: map[string]string{
				"read":       "allow",
				"glob":       "allow",
				"grep":       "allow",
				"list":       "allow",
				"todo_read":  "allow",
				"todo_write": "allow",
				"skill":      "allow",
				"question":   "allow",
				"write":      "ask",
				"edit":       "ask",
				"delete":     "ask",
				"patch":      "ask",
				"bash":       "ask",
				"webfetch":   "ask",
				"websearch":  "ask",
				"task":       "allow",
			},
		},
		Web: WebConfig{},
		Sessions: SessionsConfig{
			Storage:           "sqlite",
			Path:              "~/.local/share/ulmi/sessions.db",
			AutoCompactTokens: 100000,
		},
		Snapshots: SnapshotsConfig{
			Backend:       "cas",
			MaxFileSize:   10 << 20, // 10 MiB
			RetentionDays: 30,
		},
		TUI: TUIConfig{
			Theme:              "catppuccin-mocha",
			LeaderKey:          "ctrl+x",
			ShowThinking:       &showThinking,
			ToolOutput:         "compact",
			PrintHistoryOnExit: &printHistoryOnExit,
			StatusDirDepth:     4,
			Keybinds: map[string]string{
				"new_session": "<leader>n",
				"models":      "<leader>m",
				"sessions":    "<leader>l",
				"quit":        "<leader>q",
			},
			PromptHistory: PromptHistoryConfig{
				Storage:    "sqlite",
				Path:       "~/.local/share/ulmi/prompt-history.db",
				MaxEntries: 1000,
			},
		},
		Logging: LogConfig{
			Level:      "info",
			MaxSizeMB:  50,
			MaxAgeDays: 7,
		},
	}
}

// defaultGlobalConfigPath returns the OS-specific path to the global config file.
func defaultGlobalConfigPath() (string, error) {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "ulmi", "config.yaml"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve global config home: %w", err)
	}
	return filepath.Join(home, ".config", "ulmi", "config.yaml"), nil
}

// mergeFile reads a YAML file, performs env substitution, and merges into dst.
// Returns any warnings about unknown fields.
func mergeFile(dst *Config, path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	data = expandEnv(data)

	warns, err := detectUnknownFields(data)
	if err != nil {
		return warns, err
	}

	var src Config
	if err := yaml.Unmarshal(data, &src); err != nil {
		return warns, fmt.Errorf("parse: %w", err)
	}

	mergeInto(dst, &src)
	return warns, nil
}

// expandEnv replaces ${VAR} placeholders with the corresponding environment variable.
// Missing variables are replaced with an empty string.
var envPattern = regexp.MustCompile(`\$\{([^}]+)\}`)

func expandEnv(data []byte) []byte {
	return envPattern.ReplaceAllFunc(data, func(match []byte) []byte {
		// Extract var name between ${ and }
		name := string(match[2 : len(match)-1])
		return []byte(os.Getenv(name))
	})
}

// detectUnknownFields parses the YAML node tree and reports top-level unknown fields.
// This provides forward-compatibility warnings without failing.
func detectUnknownFields(data []byte) ([]string, error) {
	known := map[string]bool{
		"model": true, "providers": true, "models": true,
		"model_groups": true, "agents": true, "permissions": true,
		"mcp": true, "tui": true, "sessions": true, "sharing": true,
		"snapshots": true, "mentions": true, "logging": true,
		"llm": true, "web": true, "shell": true,
	}

	var node yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&node); err != nil {
		// Empty file is fine.
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, fmt.Errorf("decode: %w", err)
	}

	var warns []string
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		mapping := node.Content[0]
		if mapping.Kind == yaml.MappingNode {
			for i := 0; i < len(mapping.Content)-1; i += 2 {
				key := mapping.Content[i].Value
				if !known[key] {
					warns = append(warns, "unknown field: "+key)
				}
			}
		}
	}
	return warns, nil
}
