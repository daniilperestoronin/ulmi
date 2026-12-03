package tui_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/customcmd"
	"github.com/daniilperestoronin/ulmi/internal/slash"
)

func TestCustomSlash_ExpandAndLookup(t *testing.T) {
	t.Parallel()
	r := slash.NewRegistry([]customcmd.Command{{
		Name:     "lint",
		Template: "Run linter on {{args}}",
	}})

	custom, ok := r.Custom("lint")
	if !ok {
		t.Fatal("expected custom command")
	}

	expanded, err := customcmd.Expand(custom.Template, "internal/", ".")
	if err != nil {
		t.Fatalf("Expand: %v", err)
	}
	if !strings.Contains(expanded, "internal/") {
		t.Errorf("expanded = %q", expanded)
	}
}
