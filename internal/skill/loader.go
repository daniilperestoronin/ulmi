package skill

import (
	"fmt"
	"os"
	"path/filepath"
)

const skillFileName = "SKILL.md"

// LoadDir scans dir for skill definitions in two layouts:
//   - flat:   <dir>/<name>.md
//   - nested: <dir>/<name>/SKILL.md  (OpenCode / Cursor / Claude compatible)
//
// Files that fail to parse are collected as warnings; they do not abort loading.
func LoadDir(dir string) (skills []Skill, warnings []string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		warnings = append(warnings, fmt.Sprintf("skill dir %s: %v", dir, err))
		return nil, warnings
	}

	for _, e := range entries {
		if e.IsDir() {
			path := filepath.Join(dir, e.Name(), skillFileName)
			if _, err := os.Stat(path); err != nil {
				continue
			}
			s, err := ParseSkillFile(path)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("skip %s: %v", path, err))
				continue
			}
			skills = append(skills, s)
			continue
		}
		if filepath.Ext(e.Name()) != ".md" {
			continue
		}
		path := filepath.Join(dir, e.Name())
		s, err := ParseSkillFile(path)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("skip %s: %v", path, err))
			continue
		}
		skills = append(skills, s)
	}
	return skills, warnings
}

// SkillDirs returns every skills directory searched for a workspace, in
// increasing priority order. Later directories override earlier ones for the
// same skill name.
//
// Global (lowest priority first):
//   - ~/.agents/skills/
//   - ~/.claude/skills/
//   - ~/.config/opencode/skills/
//   - ~/.config/ulmi/skills/
//
// Project-local: walks up from cwd to the git worktree (or cwd when not in git),
// loading at each level in this order:
//   - .agents/skills/
//   - .claude/skills/
//   - .opencode/skills/
//   - .ulmi/skills/   (highest priority at that level)
func SkillDirs(cwd string) []string { //nolint:revive // Dirs would be too vague next to project vs global paths.
	dirs := globalSkillDirs()
	dirs = append(dirs, projectSkillDirs(cwd)...)
	return dirs
}

// DefaultSkillDirs is deprecated; use SkillDirs(cwd) instead.
func DefaultSkillDirs() []string {
	return SkillDirs(".")
}

// LoadUserSkills scans SkillDirs(cwd) and returns all successfully parsed
// skills. When two files define the same skill name, the later directory wins.
func LoadUserSkills(cwd string) ([]Skill, []string) {
	return LoadFromDirs(SkillDirs(cwd))
}

// LoadFromDirs loads skills from the specified directories in order.
// Same-named skills from later directories replace earlier ones.
func LoadFromDirs(dirs []string) ([]Skill, []string) {
	seen := make(map[string]int)
	out := []Skill{}
	warns := []string{}

	for _, dir := range dirs {
		skills, w := LoadDir(dir)
		warns = append(warns, w...)
		for _, s := range skills {
			if idx, ok := seen[s.Name]; ok {
				out[idx] = s
			} else {
				seen[s.Name] = len(out)
				out = append(out, s)
			}
		}
	}
	return out, warns
}

func globalSkillDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return []string{
		filepath.Join(home, ".agents", "skills"),
		filepath.Join(home, ".claude", "skills"),
		filepath.Join(home, ".config", "opencode", "skills"),
		filepath.Join(home, ".config", "ulmi", "skills"),
	}
}

func projectSkillDirs(cwd string) []string {
	root := discoverProjectRoot(cwd)
	chain := ancestorChain(cwd, root)

	dirs := make([]string, 0, len(chain)*4)
	for _, dir := range chain {
		dirs = append(dirs, skillDirsUnder(dir)...)
	}
	return dirs
}

func skillDirsUnder(root string) []string {
	return []string{
		filepath.Join(root, ".agents", "skills"),
		filepath.Join(root, ".claude", "skills"),
		filepath.Join(root, ".opencode", "skills"),
		filepath.Join(root, ".ulmi", "skills"),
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
