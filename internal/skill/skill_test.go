package skill_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/skill"
)

// ── Parsing ───────────────────────────────────────────────────────────────────

const minimalSkill = `---
name: go-testing
description: "Guidelines for Go tests"
globs:
  - "**/*_test.go"
priority: 50
---

# Go Testing Guidelines

Use table-driven tests.
`

const fullSkill = `---
name: rust-safety
description: "Rust safety rules"
globs:
  - "**/*.rs"
  - "**/Cargo.toml"
priority: 100
---

# Rust Safety

- Prefer safe code over unsafe.
- Use Result instead of panicking.
`

const noNameSkill = `---
description: "No name in frontmatter"
globs:
  - "*.go"
---

Body here.
`

func TestParseSkillBytes_Minimal(t *testing.T) {
	s, err := skill.ParseSkillBytes([]byte(minimalSkill), "go-testing.md")
	if err != nil {
		t.Fatalf("ParseSkillBytes: %v", err)
	}

	if s.Name != "go-testing" {
		t.Errorf("name = %q, want %q", s.Name, "go-testing")
	}
	if s.Description != "Guidelines for Go tests" {
		t.Errorf("description = %q", s.Description)
	}
	if len(s.Globs) != 1 || s.Globs[0] != "**/*_test.go" {
		t.Errorf("globs = %v", s.Globs)
	}
	if s.Priority != 50 {
		t.Errorf("priority = %d, want 50", s.Priority)
	}
	if !strings.Contains(s.Content, "table-driven") {
		t.Errorf("content missing body: %q", s.Content)
	}
}

func TestParseSkillBytes_Full(t *testing.T) {
	s, err := skill.ParseSkillBytes([]byte(fullSkill), "rust-safety.md")
	if err != nil {
		t.Fatalf("ParseSkillBytes: %v", err)
	}
	if s.Priority != 100 {
		t.Errorf("priority = %d, want 100", s.Priority)
	}
	if len(s.Globs) != 2 {
		t.Errorf("globs count = %d, want 2", len(s.Globs))
	}
}

func TestParseSkillBytes_NameFromFilename(t *testing.T) {
	s, err := skill.ParseSkillBytes([]byte(noNameSkill), "/path/to/my-skill.md")
	if err != nil {
		t.Fatalf("ParseSkillBytes: %v", err)
	}
	if s.Name != "my-skill" {
		t.Errorf("name = %q, want %q (derived from filename)", s.Name, "my-skill")
	}
}

func TestParseSkillBytes_NameFromSkillDir(t *testing.T) {
	s, err := skill.ParseSkillBytes([]byte(noNameSkill), "/path/to/git-release/SKILL.md")
	if err != nil {
		t.Fatalf("ParseSkillBytes: %v", err)
	}
	if s.Name != "git-release" {
		t.Errorf("name = %q, want %q (derived from parent dir)", s.Name, "git-release")
	}
}

func TestParseSkillBytes_MissingFrontmatter(t *testing.T) {
	_, err := skill.ParseSkillBytes([]byte("No frontmatter."), "bad.md")
	if err == nil {
		t.Error("expected error for missing frontmatter")
	}
}

func TestParseSkillBytes_UnterminatedFrontmatter(t *testing.T) {
	_, err := skill.ParseSkillBytes([]byte("---\nname: foo\n"), "bad.md")
	if err == nil {
		t.Error("expected error for unterminated frontmatter")
	}
}

func TestParseSkillFile_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "my-skill.md")
	if err := os.WriteFile(path, []byte(minimalSkill), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	s, err := skill.ParseSkillFile(path)
	if err != nil {
		t.Fatalf("ParseSkillFile: %v", err)
	}
	if s.Source != path {
		t.Errorf("source = %q, want %q", s.Source, path)
	}
}

// ── Loading ───────────────────────────────────────────────────────────────────

func writeSkill(t *testing.T, dir, filename, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, filename), []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func writeNestedSkill(t *testing.T, dir, skillName, content string) {
	t.Helper()
	skillDir := filepath.Join(dir, skillName)
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestLoadDir_Empty(t *testing.T) {
	skills, warns := skill.LoadDir(t.TempDir())
	if len(skills) != 0 || len(warns) != 0 {
		t.Errorf("expected empty results, got skills=%d warns=%d", len(skills), len(warns))
	}
}

func TestLoadDir_MissingDir(t *testing.T) {
	skills, warns := skill.LoadDir("/nonexistent/skills")
	if len(skills) != 0 || len(warns) != 0 {
		t.Errorf("expected empty results for missing dir")
	}
}

func TestLoadDir_ParsesFiles(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "alpha.md", minimalSkill)
	writeSkill(t, dir, "beta.md", fullSkill)
	writeSkill(t, dir, "readme.txt", "not a skill")

	skills, warns := skill.LoadDir(dir)
	if len(warns) != 0 {
		t.Errorf("unexpected warnings: %v", warns)
	}
	if len(skills) != 2 {
		t.Errorf("skills count = %d, want 2", len(skills))
	}
}

func TestLoadDir_InvalidFile_Warning(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "bad.md", "no frontmatter")

	skills, warns := skill.LoadDir(dir)
	if len(skills) != 0 {
		t.Errorf("expected 0 skills for invalid file, got %d", len(skills))
	}
	if len(warns) != 1 {
		t.Errorf("expected 1 warning, got %d: %v", len(warns), warns)
	}
}

func TestLoadDir_NestedSkillMD(t *testing.T) {
	dir := t.TempDir()
	writeNestedSkill(t, dir, "git-release", minimalSkill)

	skills, warns := skill.LoadDir(dir)
	if len(warns) != 0 {
		t.Errorf("unexpected warnings: %v", warns)
	}
	if len(skills) != 1 {
		t.Fatalf("skills count = %d, want 1", len(skills))
	}
	if skills[0].Name != "go-testing" {
		t.Errorf("name = %q, want go-testing", skills[0].Name)
	}
}

func TestLoadDir_NestedAndFlat(t *testing.T) {
	dir := t.TempDir()
	writeSkill(t, dir, "flat.md", fullSkill)
	writeNestedSkill(t, dir, "nested", minimalSkill)

	skills, warns := skill.LoadDir(dir)
	if len(warns) != 0 {
		t.Errorf("unexpected warnings: %v", warns)
	}
	if len(skills) != 2 {
		t.Errorf("skills count = %d, want 2", len(skills))
	}
}

func TestSkillDirs_IncludesCompatibilityPaths(t *testing.T) {
	dirs := skill.SkillDirs("/tmp/project")
	wantSuffixes := []string{
		".agents/skills",
		".claude/skills",
		".config/opencode/skills",
		".config/ulmi/skills",
		".opencode/skills",
		".ulmi/skills",
	}
	for _, suffix := range wantSuffixes {
		found := false
		for _, d := range dirs {
			if strings.HasSuffix(filepath.ToSlash(d), suffix) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("SkillDirs missing path suffix %q in %v", suffix, dirs)
		}
	}
}

func TestLoadFromDirs_CompatibilityLayoutOverridesGlobal(t *testing.T) {
	global := t.TempDir()
	project := t.TempDir()

	writeSkill(t, global, "go.md", "---\nname: go\ndescription: global\nglobs:\n  - '*.go'\n---\nGlobal body.")
	writeNestedSkill(t, filepath.Join(project, ".opencode", "skills"), "go", "---\nname: go\ndescription: opencode\nglobs:\n  - '*.go'\n---\nOpenCode body.")

	skills, warns := skill.LoadFromDirs([]string{global, filepath.Join(project, ".opencode", "skills")})
	if len(warns) != 0 {
		t.Errorf("warnings: %v", warns)
	}
	if len(skills) != 1 {
		t.Fatalf("skills count = %d, want 1", len(skills))
	}
	if skills[0].Description != "opencode" {
		t.Errorf("expected opencode layout to win, got description = %q", skills[0].Description)
	}
}

func TestLoadFromDirs_WalkUpPriority(t *testing.T) {
	root := t.TempDir()
	pkg := filepath.Join(root, "packages", "app")
	if err := os.MkdirAll(pkg, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	writeNestedSkill(t, filepath.Join(root, ".claude", "skills"), "deploy",
		"---\nname: deploy\ndescription: root\nglobs:\n  - '*.go'\n---\nRoot.")
	writeNestedSkill(t, filepath.Join(pkg, ".claude", "skills"), "deploy",
		"---\nname: deploy\ndescription: nested\nglobs:\n  - '*.go'\n---\nNested.")

	skills, warns := skill.LoadFromDirs([]string{
		filepath.Join(root, ".claude", "skills"),
		filepath.Join(pkg, ".claude", "skills"),
	})
	if len(warns) != 0 {
		t.Errorf("warnings: %v", warns)
	}
	var deploy skill.Skill
	for _, s := range skills {
		if s.Name == "deploy" {
			deploy = s
		}
	}
	if deploy.Name == "" {
		t.Fatal("deploy skill not found")
	}
	if deploy.Description != "nested" {
		t.Errorf("description = %q, want nested (closer to cwd wins)", deploy.Description)
	}
}

func TestLoadFromDirs_ProjectLocalOverrides(t *testing.T) {
	global := t.TempDir()
	project := t.TempDir()

	writeSkill(t, global, "go.md", "---\nname: go\ndescription: global\nglobs:\n  - '*.go'\n---\nGlobal body.")
	writeSkill(t, project, "go.md", "---\nname: go\ndescription: project\nglobs:\n  - '*.go'\n---\nProject body.")

	skills, warns := skill.LoadFromDirs([]string{global, project})
	if len(warns) != 0 {
		t.Errorf("warnings: %v", warns)
	}
	if len(skills) != 1 {
		t.Fatalf("skills count = %d, want 1 (deduplicated)", len(skills))
	}
	if skills[0].Description != "project" {
		t.Errorf("expected project-local to win, got description = %q", skills[0].Description)
	}
}

// ── Glob matching ─────────────────────────────────────────────────────────────

func TestMatchGlob_SimplePattern(t *testing.T) {
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"*.go", "main.go", true},
		{"*.go", "main.ts", false},
		{"*.go", "pkg/main.go", false}, // no ** so no recursion
		{"**/*.go", "main.go", true},
		{"**/*.go", "pkg/main.go", true},
		{"**/*.go", "a/b/c/main.go", true},
		{"**/*.go", "main.ts", false},
		{"**/*_test.go", "internal/agent/engine_test.go", true},
		{"**/*_test.go", "internal/agent/engine.go", false},
		{"**/testdata/**", "internal/testdata/fixture.json", true},
		{"**/testdata/**", "internal/foo/bar.go", false},
		{"*.md", "README.md", true},
		{"*.md", "docs/README.md", false},
		{"**", "any/path/here.go", true},
		{"**", "foo", true},
	}

	for _, tc := range cases {
		t.Run(tc.pattern+"~"+tc.path, func(t *testing.T) {
			got := skill.MatchGlob(tc.pattern, tc.path)
			if got != tc.want {
				t.Errorf("MatchGlob(%q, %q) = %v, want %v", tc.pattern, tc.path, got, tc.want)
			}
		})
	}
}

// ── Match ─────────────────────────────────────────────────────────────────────

func TestMatch_ReturnsMatchingSkills(t *testing.T) {
	skills := []skill.Skill{
		{Name: "go-testing", Globs: []string{"**/*_test.go"}, Priority: 10},
		{Name: "go-general", Globs: []string{"**/*.go"}, Priority: 5},
		{Name: "rust", Globs: []string{"**/*.rs"}, Priority: 20},
	}
	files := []string{"internal/agent/engine_test.go", "internal/agent/engine.go"}

	matched := skill.Match(skills, files)
	if len(matched) != 2 {
		t.Fatalf("matched count = %d, want 2", len(matched))
	}
	// Higher priority first.
	if matched[0].Name != "go-testing" {
		t.Errorf("matched[0].Name = %q, want go-testing", matched[0].Name)
	}
}

func TestMatch_NoMatch(t *testing.T) {
	skills := []skill.Skill{
		{Name: "rust", Globs: []string{"**/*.rs"}},
	}
	files := []string{"main.go", "internal/foo.go"}

	if got := skill.Match(skills, files); len(got) != 0 {
		t.Errorf("expected no match, got %v", got)
	}
}

func TestMatch_EmptyFiles(t *testing.T) {
	skills := []skill.Skill{{Name: "go", Globs: []string{"**/*.go"}}}
	if got := skill.Match(skills, nil); len(got) != 0 {
		t.Errorf("expected no match for empty files")
	}
}

func TestMatch_SortedByPriority(t *testing.T) {
	skills := []skill.Skill{
		{Name: "low", Globs: []string{"*.go"}, Priority: 1},
		{Name: "high", Globs: []string{"*.go"}, Priority: 100},
		{Name: "mid", Globs: []string{"*.go"}, Priority: 50},
	}
	matched := skill.Match(skills, []string{"main.go"})
	if len(matched) != 3 {
		t.Fatalf("matched count = %d, want 3", len(matched))
	}
	if matched[0].Name != "high" || matched[1].Name != "mid" || matched[2].Name != "low" {
		names := make([]string, len(matched))
		for i, s := range matched {
			names[i] = s.Name
		}
		t.Errorf("unexpected order: %v", names)
	}
}

// ── InjectIntoPrompt ──────────────────────────────────────────────────────────

func TestInjectIntoPrompt_EmptySkills(t *testing.T) {
	prompt := "You are a helpful assistant."
	got := skill.InjectIntoPrompt(prompt, nil)
	if got != prompt {
		t.Errorf("with no skills, prompt should be unchanged")
	}
}

func TestInjectIntoPrompt_PrependSection(t *testing.T) {
	skills := []skill.Skill{
		{Name: "go-testing", Content: "Use table-driven tests."},
	}
	prompt := "You are a Go expert."
	got := skill.InjectIntoPrompt(prompt, skills)

	if !strings.HasPrefix(got, "# Active Skill Instructions") {
		t.Errorf("expected active section at start, got: %q", got[:min(50, len(got))])
	}
	if !strings.Contains(got, "go-testing") {
		t.Errorf("skill name missing from injected prompt")
	}
	if !strings.Contains(got, "table-driven") {
		t.Errorf("skill content missing from injected prompt")
	}
	if !strings.HasSuffix(strings.TrimSpace(got), "You are a Go expert.") {
		t.Errorf("original prompt should be at end")
	}
}

func TestInjectIntoPrompt_MultipleSkills(t *testing.T) {
	skills := []skill.Skill{
		{Name: "a", Content: "Skill A content."},
		{Name: "b", Content: "Skill B content."},
	}
	got := skill.InjectIntoPrompt("base prompt", skills)
	if !strings.Contains(got, "Skill A content") || !strings.Contains(got, "Skill B content") {
		t.Error("both skill contents should be in the prompt")
	}
}

// ── ScanWorkspace ─────────────────────────────────────────────────────────────

func TestScanWorkspace_Basic(t *testing.T) {
	root := t.TempDir()
	// Create some files
	os.WriteFile(filepath.Join(root, "main.go"), []byte(""), 0o644)            //nolint:errcheck
	os.MkdirAll(filepath.Join(root, "internal"), 0o755)                        //nolint:errcheck
	os.WriteFile(filepath.Join(root, "internal", "foo.go"), []byte(""), 0o644) //nolint:errcheck

	files, err := skill.ScanWorkspace(root, 5)
	if err != nil {
		t.Fatalf("ScanWorkspace: %v", err)
	}
	if len(files) < 2 {
		t.Errorf("expected at least 2 files, got %d: %v", len(files), files)
	}
}

func TestScanWorkspace_DepthLimit(t *testing.T) {
	root := t.TempDir()
	// Create deep nesting: root/a/b/c/deep.go
	deep := filepath.Join(root, "a", "b", "c")
	os.MkdirAll(deep, 0o755)                                           //nolint:errcheck
	os.WriteFile(filepath.Join(deep, "deep.go"), []byte(""), 0o644)    //nolint:errcheck
	os.WriteFile(filepath.Join(root, "shallow.go"), []byte(""), 0o644) //nolint:errcheck

	// With depth=1 only root's immediate children should be found.
	files, err := skill.ScanWorkspace(root, 1)
	if err != nil {
		t.Fatalf("ScanWorkspace: %v", err)
	}
	for _, f := range files {
		if strings.Contains(f, "deep.go") {
			t.Errorf("deep file should not be returned with maxDepth=1, got %q", f)
		}
	}
}

func TestScanWorkspace_SkipsHiddenDirs(t *testing.T) {
	root := t.TempDir()
	hidden := filepath.Join(root, ".git")
	os.MkdirAll(hidden, 0o755)                                      //nolint:errcheck
	os.WriteFile(filepath.Join(hidden, "HEAD"), []byte(""), 0o644)  //nolint:errcheck
	os.WriteFile(filepath.Join(root, "main.go"), []byte(""), 0o644) //nolint:errcheck

	files, err := skill.ScanWorkspace(root, 5)
	if err != nil {
		t.Fatalf("ScanWorkspace: %v", err)
	}
	for _, f := range files {
		if strings.Contains(f, ".git") {
			t.Errorf("hidden dir should be skipped, got %q", f)
		}
	}
}
