package agent_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
)

func writeAgentFile(t *testing.T, dir, filename, content string) {
	t.Helper()
	path := filepath.Join(dir, filename)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestLoadDir_Empty(t *testing.T) {
	dir := t.TempDir()
	defs, warns := agent.LoadDir(dir)
	if len(defs) != 0 {
		t.Errorf("defs: want 0, got %d", len(defs))
	}
	if len(warns) != 0 {
		t.Errorf("warns: want 0, got %d", len(warns))
	}
}

func TestLoadDir_MissingDir(t *testing.T) {
	defs, warns := agent.LoadDir("/nonexistent/path/agents")
	if len(defs) != 0 {
		t.Errorf("defs: want 0, got %d", len(defs))
	}
	// Missing directory is silently ignored (not a warning).
	if len(warns) != 0 {
		t.Errorf("warns: want 0, got %d: %v", len(warns), warns)
	}
}

func TestLoadDir_ParsesMarkdownFiles(t *testing.T) {
	dir := t.TempDir()
	writeAgentFile(t, dir, "alpha.md", minimalAgent)
	writeAgentFile(t, dir, "beta.md", fullAgent)
	// Non-.md files are ignored.
	writeAgentFile(t, dir, "readme.txt", "not an agent")

	defs, warns := agent.LoadDir(dir)
	if len(warns) != 0 {
		t.Errorf("unexpected warnings: %v", warns)
	}
	if len(defs) != 2 {
		t.Errorf("defs count: want 2, got %d", len(defs))
	}
}

func TestLoadDir_InvalidFile_ProducesWarning(t *testing.T) {
	dir := t.TempDir()
	writeAgentFile(t, dir, "bad.md", "no frontmatter here")

	defs, warns := agent.LoadDir(dir)
	if len(defs) != 0 {
		t.Errorf("defs: want 0 for invalid file, got %d", len(defs))
	}
	if len(warns) != 1 {
		t.Errorf("warns: want 1, got %d: %v", len(warns), warns)
	}
}

func TestLoadFromDirs_ProjectLocalOverridesGlobal(t *testing.T) {
	// Agent "alpha" exists in both global and project dirs.
	// The project-local version should win.
	global := t.TempDir()
	project := t.TempDir()

	globalContent := "---\nname: alpha\ndescription: \"Global alpha\"\n---\nGlobal body."
	projectContent := "---\nname: alpha\ndescription: \"Project alpha\"\n---\nProject body."

	writeAgentFile(t, global, "alpha.md", globalContent)
	writeAgentFile(t, project, "alpha.md", projectContent)

	defs, warns := agent.LoadFromDirs([]string{global, project})
	if len(warns) != 0 {
		t.Errorf("unexpected warnings: %v", warns)
	}
	if len(defs) != 1 {
		t.Errorf("defs count: want 1 (deduplicated), got %d", len(defs))
	}
	if defs[0].Description != "Project alpha" {
		t.Errorf("expected project-local agent to win, got description = %q", defs[0].Description)
	}
}

func TestLoadFromDirs_MergesMultipleDirs(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()

	writeAgentFile(t, dir1, "agent1.md", "---\nname: agent1\ndescription: one\n---\nBody.")
	writeAgentFile(t, dir2, "agent2.md", "---\nname: agent2\ndescription: two\n---\nBody.")

	defs, warns := agent.LoadFromDirs([]string{dir1, dir2})
	if len(warns) != 0 {
		t.Errorf("warnings: %v", warns)
	}
	if len(defs) != 2 {
		t.Fatalf("defs count: want 2, got %d", len(defs))
	}
}

// ── Registry ──────────────────────────────────────────────────────────────────

func TestRegistry_ContainsBuiltins(t *testing.T) {
	r := agent.NewRegistry()
	for _, name := range []string{"build", "plan"} {
		if _, ok := r.Lookup(name); !ok {
			t.Errorf("registry missing builtin %q", name)
		}
	}
}

func TestRegistry_Register_NewAgent(t *testing.T) {
	r := agent.NewRegistry()
	def := agent.Def{Name: "custom", Description: "test", Mode: agent.ModeCustom}
	r.Register(def)

	got, ok := r.Lookup("custom")
	if !ok {
		t.Fatal("Lookup('custom') returned false after Register")
	}
	if got.Description != "test" {
		t.Errorf("description = %q, want %q", got.Description, "test")
	}
}

func TestRegistry_Register_OverridesBuiltin(t *testing.T) {
	r := agent.NewRegistry()
	override := agent.Def{Name: "build", Description: "overridden build", Mode: agent.ModeCustom}
	r.Register(override)

	got, _ := r.Lookup("build")
	if got.Description != "overridden build" {
		t.Errorf("builtin not overridden: description = %q", got.Description)
	}
}

func TestRegistry_All_BuiltinsFirst(t *testing.T) {
	r := agent.NewRegistry()
	r.Register(agent.Def{Name: "zzz-custom"})

	all := r.All()
	if len(all) < 4 {
		t.Fatalf("All() returned %d, want ≥4", len(all))
	}
	if all[0].Name != "build" {
		t.Errorf("All()[0].Name = %q, want %q", all[0].Name, "build")
	}
	if all[1].Name != "plan" {
		t.Errorf("All()[1].Name = %q, want %q", all[1].Name, "plan")
	}
	if all[2].Name != "ask" {
		t.Errorf("All()[2].Name = %q, want %q", all[2].Name, "ask")
	}
	if all[3].Name != "zzz-custom" {
		t.Errorf("All()[3].Name = %q, want %q", all[3].Name, "zzz-custom")
	}
}

func TestRegistry_RegisterAll(t *testing.T) {
	r := agent.NewRegistry()
	defs := []agent.Def{
		{Name: "a", Mode: agent.ModeCustom},
		{Name: "b", Mode: agent.ModeCustom},
	}
	r.RegisterAll(defs)

	if r.Len() != 5 { // build + plan + ask + a + b
		t.Errorf("Len() = %d, want 5", r.Len())
	}
}

func TestRegistry_Len(t *testing.T) {
	r := agent.NewRegistry()
	if r.Len() != 3 {
		t.Errorf("Len() = %d, want 3 (build, plan, ask)", r.Len())
	}
}
