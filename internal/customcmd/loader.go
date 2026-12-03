package customcmd

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// LoadDir scans dir for flat *.md command files.
// Files that fail to parse are collected as warnings; they do not abort loading.
func LoadDir(dir string) (commands []Command, warnings []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		warnings = append(warnings, fmt.Sprintf("command dir %s: %v", dir, err))
		return nil, warnings
	}

	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".md" {
			continue
		}
		path := filepath.Join(dir, e.Name())
		cmd, err := ParseFile(path)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("skip %s: %v", path, err))
			continue
		}
		commands = append(commands, cmd)
	}
	return commands, warnings
}

// CommandDirs returns every commands directory searched for a workspace, in
// increasing priority order. Later directories override earlier ones for the
// same command name.
//
// Global (lowest priority first):
//   - ~/.claude/commands/
//   - ~/.cursor/commands/
//   - ~/.config/opencode/commands/
//   - ~/.config/ulmi/commands/
//
// Project-local: walks up from cwd to the git worktree (or cwd when not in git),
// loading at each level in this order:
//   - .claude/commands/
//   - .cursor/commands/
//   - .opencode/commands/
//   - .ulmi/commands/   (highest priority at that level)
func CommandDirs(cwd string) []string {
	dirs := globalCommandDirs()
	dirs = append(dirs, ProjectCommandDirs(cwd)...)
	return dirs
}

// LoadUserCommands scans CommandDirs(cwd) and returns all successfully parsed
// commands. When two files define the same command name, the later directory wins.
func LoadUserCommands(cwd string) ([]Command, []string) {
	return LoadFromDirs(CommandDirs(cwd))
}

// LoadFromDirs loads commands from the specified directories in order.
// Same-named commands from later directories replace earlier ones.
func LoadFromDirs(dirs []string) ([]Command, []string) {
	seen := make(map[string]int)
	out := []Command{}
	warns := []string{}

	for _, dir := range dirs {
		cmds, w := LoadDir(dir)
		warns = append(warns, w...)
		for _, c := range cmds {
			if idx, ok := seen[c.Name]; ok {
				out[idx] = c
			} else {
				seen[c.Name] = len(out)
				out = append(out, c)
			}
		}
	}
	return out, warns
}

func globalCommandDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return []string{
		filepath.Join(home, ".claude", "commands"),
		filepath.Join(home, ".cursor", "commands"),
		filepath.Join(home, ".config", "opencode", "commands"),
		filepath.Join(home, ".config", "ulmi", "commands"),
	}
}

// ProjectCommandDirs returns project command directories in discovery order,
// including ancestors up to the workspace root, without global directories.
func ProjectCommandDirs(cwd string) []string {
	root := discoverProjectRoot(cwd)
	chain := ancestorChain(cwd, root)
	globals := globalCommandDirs()

	dirs := make([]string, 0, len(chain)*4)
	for _, dir := range chain {
		for _, path := range commandDirsUnder(dir) {
			// A workspace under the home directory can discover global command
			// directories again while walking ancestors. They remain global.
			if !slices.Contains(globals, path) {
				dirs = append(dirs, path)
			}
		}
	}
	return dirs
}

func commandDirsUnder(root string) []string {
	return []string{
		filepath.Join(root, ".claude", "commands"),
		filepath.Join(root, ".cursor", "commands"),
		filepath.Join(root, ".opencode", "commands"),
		filepath.Join(root, ".ulmi", "commands"),
	}
}

func discoverProjectRoot(cwd string) string {
	dir, err := filepath.Abs(cwd)
	if err != nil {
		return cwd
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return dir
		}
		dir = parent
	}
}

// ancestorChain returns [gitRoot, …, cwd] so later entries have higher priority.
func ancestorChain(cwd, root string) []string {
	cwdAbs, err := filepath.Abs(cwd)
	if err != nil {
		return []string{cwd}
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return []string{cwdAbs}
	}

	var chain []string
	dir := cwdAbs
	for {
		chain = append(chain, dir)
		if dir == rootAbs {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain
}
