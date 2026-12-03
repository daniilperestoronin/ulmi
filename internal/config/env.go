package config

import (
	"os"
	"strings"
)

const (
	defaultEditor    = "vi"
	defaultShellName = "sh"
)

// resolveEnv fills empty fields from the process environment after YAML merge.
// Tools and the TUI then read these values from Config instead of calling
// os.Getenv. EDITOR is resolved here as well so call sites can stay env-free;
// AGENTS.md still permits a direct EDITOR fallback outside this package.
func resolveEnv(cfg *Config) {
	if strings.TrimSpace(cfg.Web.Search.APIKey) == "" {
		cfg.Web.Search.APIKey = strings.TrimSpace(os.Getenv("EXA_API_KEY"))
	}
	if strings.TrimSpace(cfg.TUI.FileOpener.Editor) == "" {
		ed := strings.TrimSpace(os.Getenv("EDITOR"))
		if ed == "" {
			ed = strings.TrimSpace(os.Getenv("VISUAL"))
		}
		if ed != "" {
			cfg.TUI.FileOpener.Editor = ed
		}
	}
	if strings.TrimSpace(cfg.Shell) == "" {
		cfg.Shell = strings.TrimSpace(os.Getenv("SHELL"))
	}
}

// ShellName returns the login-shell basename for TUI labels (e.g. "zsh").
// An empty or slash-only path yields "sh".
func ShellName(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return defaultShellName
	}
	if i := strings.LastIndex(path, "/"); i >= 0 {
		path = path[i+1:]
	}
	if path == "" {
		return defaultShellName
	}
	return path
}

// EditorOrDefault returns the configured editor, or "vi" when unset.
func (c FileOpenerConfig) EditorOrDefault() string {
	if s := strings.TrimSpace(c.Editor); s != "" {
		return s
	}
	return defaultEditor
}
