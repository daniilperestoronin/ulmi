package agent

import (
	"fmt"
	"os"
	"path/filepath"
)

// LoadDir scans dir for *.md files and parses each as a user-defined agent.
// Files that fail to parse are collected as warnings; they do not abort loading.
// Returns the parsed definitions and a slice of non-fatal warnings.
func LoadDir(dir string) (defs []Def, warnings []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		warnings = append(warnings, fmt.Sprintf("agent dir %s: %v", dir, err))
		return nil, warnings
	}

	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".md" {
			continue
		}
		path := filepath.Join(dir, e.Name())
		def, err := ParseAgentFile(path)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("skip %s: %v", path, err))
			continue
		}
		defs = append(defs, def)
	}
	return defs, warnings
}

// DefaultAgentDirs returns the standard directories searched for user-defined
// agent files, in increasing priority order:
//
//  1. ~/.config/ulmi/agents/   (global per-user agents)
//  2. .ulmi/agents/            (project-local agents, highest priority)
func DefaultAgentDirs() []string {
	dirs := make([]string, 0, 2)

	// Global user config directory.
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".config", "ulmi", "agents"))
	}

	// Project-local directory (relative to cwd).
	dirs = append(dirs, filepath.Join(".ulmi", "agents"))

	return dirs
}

// LoadUserAgents scans DefaultAgentDirs and returns all successfully parsed
// agent definitions.  Definitions from project-local dirs override same-named
// definitions from global dirs (last-write-wins).
//
// The second return value aggregates non-fatal warnings from all directories.
func LoadUserAgents() ([]Def, []string) {
	return LoadFromDirs(DefaultAgentDirs())
}

// LoadFromDirs loads user-defined agents from the specified directories in
// order. When two files define the same agent name, the later directory wins.
func LoadFromDirs(dirs []string) ([]Def, []string) {
	seen := make(map[string]int) // name → index in out
	out := []Def{}
	warns := []string{}

	for _, dir := range dirs {
		defs, w := LoadDir(dir)
		warns = append(warns, w...)
		for _, d := range defs {
			if idx, ok := seen[d.Name]; ok {
				out[idx] = d // project-local overrides global
			} else {
				seen[d.Name] = len(out)
				out = append(out, d)
			}
		}
	}
	return out, warns
}
