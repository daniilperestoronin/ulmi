package builtin_test

import (
	"slices"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/tool/builtin"
)

func TestNewRegistry_DefaultTools(t *testing.T) {
	t.Parallel()

	reg := builtin.NewRegistry(nil)
	got := make([]string, 0, len(reg.Tools()))
	for _, candidate := range reg.Tools() {
		got = append(got, candidate.Name())
	}
	want := []string{
		"read", "write", "edit", "delete", "glob", "grep", "list", "bash",
		"todo_read", "todo_write", "patch", "webfetch", "websearch",
	}
	if !slices.Equal(got, want) {
		t.Errorf("tool names: want %v, got %v", want, got)
	}
}

func TestNewRegistry_WebSearchDisabled(t *testing.T) {
	t.Parallel()

	disabled := false
	cfg := &config.Config{Web: config.WebConfig{
		Search: config.WebSearchConfig{Enabled: &disabled},
	}}
	reg := builtin.NewRegistry(cfg)
	if _, ok := reg.Get("websearch"); ok {
		t.Fatal("websearch must not be registered when disabled")
	}
	if _, ok := reg.Get("webfetch"); !ok {
		t.Fatal("webfetch must remain registered")
	}
}
