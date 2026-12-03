package slash_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/customcmd"
	"github.com/daniilperestoronin/ulmi/internal/slash"
)

func TestRegistry_ParseAllFilterCustom_WithoutGlobal(t *testing.T) {
	t.Parallel()

	r := slash.NewRegistry([]customcmd.Command{{
		Name:        "ship",
		Description: "Ship it",
	}})

	cmd, ok := r.Parse("/help")
	if !ok || cmd.Action != slash.ActionHelp {
		t.Fatalf("Parse(/help) = %+v ok=%v", cmd, ok)
	}

	cmd, args, ok := r.ParseWithArgs("/ship now")
	if !ok || !cmd.Custom || args != "now" {
		t.Fatalf("ParseWithArgs(/ship now) = %+v %q ok=%v", cmd, args, ok)
	}

	all := r.All()
	if len(all) < 2 {
		t.Fatalf("All len = %d, want builtins plus custom", len(all))
	}
	var foundCustom bool
	for _, c := range all {
		if c.Name == "ship" && c.Custom {
			foundCustom = true
			break
		}
	}
	if !foundCustom {
		t.Fatal("All must include custom /ship")
	}

	matches := r.Filter("/shi")
	if len(matches) != 1 || matches[0].Name != "ship" {
		t.Fatalf("Filter(/shi) = %+v, want [ship]", matches)
	}
	auto := r.Autocomplete("/shi")
	if len(auto) != len(matches) || auto[0].Name != matches[0].Name {
		t.Fatalf("Filter must match Autocomplete: %+v vs %+v", matches, auto)
	}

	c, ok := r.Custom("ship")
	if !ok || c.Name != "ship" {
		t.Fatalf("Custom(ship) = %+v ok=%v", c, ok)
	}
	if _, ok := r.Custom("help"); ok {
		t.Fatal("Custom must not return a built-in")
	}
}
