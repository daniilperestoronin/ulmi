package slash_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/customcmd"
	"github.com/daniilperestoronin/ulmi/internal/slash"
)

func TestParseWithArgs_BuiltinWithArgs(t *testing.T) {
	t.Parallel()
	cmd, args, ok := registry(t).ParseWithArgs("/batch explore audit")
	if !ok {
		t.Fatal("expected match")
	}
	if cmd.Action != slash.ActionBatch {
		t.Errorf("action = %q", cmd.Action)
	}
	if args != "explore audit" {
		t.Errorf("args = %q", args)
	}
}

func TestParseWithArgs_BuiltinNoArgs(t *testing.T) {
	t.Parallel()
	cmd, args, ok := registry(t).ParseWithArgs("/help")
	if !ok {
		t.Fatal("expected match")
	}
	if cmd.Action != slash.ActionHelp {
		t.Errorf("action = %q", cmd.Action)
	}
	if args != "" {
		t.Errorf("args = %q, want empty", args)
	}
}

func TestParseWithArgs_CustomCommand(t *testing.T) {
	t.Parallel()
	r := slash.NewRegistry([]customcmd.Command{{
		Name:        "ship",
		Description: "Deploy to staging",
		Template:    "ship it",
	}})

	cmd, args, ok := r.ParseWithArgs("/ship now")
	if !ok {
		t.Fatal("expected match")
	}
	if cmd.Action != slash.ActionCustom {
		t.Errorf("action = %q", cmd.Action)
	}
	if !cmd.Custom {
		t.Error("expected Custom=true")
	}
	if args != "now" {
		t.Errorf("args = %q", args)
	}
}

func TestRegistry_BuiltinConflictSkipped(t *testing.T) {
	t.Parallel()
	r := slash.NewRegistry([]customcmd.Command{{
		Name:     "help",
		Template: "override",
	}})

	if _, ok := r.Custom("help"); ok {
		t.Error("custom help should be skipped")
	}
	conflicts := r.Conflicts()
	if len(conflicts) != 1 || conflicts[0] != "help" {
		t.Fatalf("conflicts = %v", conflicts)
	}
	_, ok := r.Parse("/help")
	if !ok {
		t.Fatal("built-in /help should still work")
	}
}

func TestAll_IncludesCustomCommands(t *testing.T) {
	t.Parallel()
	builtins := registry(t)
	builtinCount := len(builtins.All())

	r := slash.NewRegistry([]customcmd.Command{{
		Name:         "review-local",
		Description:  "Review local changes",
		ArgumentHint: "[path]",
		Template:     "review",
	}})

	all := r.All()
	if len(all) != builtinCount+1 {
		t.Fatalf("All() len = %d, want %d", len(all), builtinCount+1)
	}

	found := false
	for _, cmd := range all {
		if cmd.Name == "review-local" {
			found = true
			if !cmd.Custom || cmd.Action != slash.ActionCustom {
				t.Errorf("custom cmd metadata wrong: %+v", cmd)
			}
			if cmd.ArgumentHint != "[path]" {
				t.Errorf("argument-hint = %q", cmd.ArgumentHint)
			}
		}
	}
	if !found {
		t.Fatal("custom command missing from All()")
	}
}

func TestAutocomplete_IncludesCustom(t *testing.T) {
	t.Parallel()
	r := slash.NewRegistry([]customcmd.Command{{
		Name:        "deploy",
		Description: "Deploy app",
		Template:    "deploy",
	}})

	matches := r.Autocomplete("/de")
	found := false
	for _, m := range matches {
		if m.Name == "deploy" && m.Custom {
			found = true
		}
	}
	if !found {
		t.Error("expected custom /deploy in autocomplete")
	}
}

func TestAutocomplete_BareSlashIncludesCustom(t *testing.T) {
	t.Parallel()
	r := slash.NewRegistry([]customcmd.Command{{
		Name:     "test",
		Template: "run tests",
	}})

	matches := r.Autocomplete("/")
	if len(matches) <= len(r.All())-1 {
		t.Error("bare / should include custom commands")
	}
}

func TestRegistry_CustomLookup(t *testing.T) {
	t.Parallel()
	r := slash.NewRegistry([]customcmd.Command{{
		Name:     "lint",
		Template: "lint all",
	}})

	c, ok := r.Custom("lint")
	if !ok || c.Name != "lint" {
		t.Fatalf("Custom = %+v, %v", c, ok)
	}
}

func TestParseWithArgs_ModelInline(t *testing.T) {
	t.Parallel()
	cmd, args, ok := registry(t).ParseWithArgs("/model ollama/qwen3")
	if !ok {
		t.Fatal("expected match")
	}
	if cmd.Action != slash.ActionModel {
		t.Errorf("action = %q", cmd.Action)
	}
	if args != "ollama/qwen3" {
		t.Errorf("args = %q", args)
	}
}

func TestParseWithArgs_GoalText(t *testing.T) {
	t.Parallel()
	cmd, args, ok := registry(t).ParseWithArgs("/goal Ship the auth refactor")
	if !ok {
		t.Fatal("expected match")
	}
	if cmd.Action != slash.ActionGoal {
		t.Errorf("action = %q", cmd.Action)
	}
	if args != "Ship the auth refactor" {
		t.Errorf("args = %q", args)
	}
}

func TestLoadWarnings_OnRegistry(t *testing.T) {
	t.Parallel()
	r := registry(t)
	r.SetLoadWarnings([]string{"bad command file"})
	got := r.LoadWarnings()
	if len(got) != 1 || got[0] != "bad command file" {
		t.Fatalf("LoadWarnings = %v", got)
	}
}
