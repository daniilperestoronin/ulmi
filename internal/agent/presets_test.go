package agent_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/agent"
)

func TestDef_PreferCheapModel(t *testing.T) {
	wantCheap := map[string]bool{
		"explore":      true,
		"verifier":     true,
		"bash-runner":  true,
		"lsp-explore":  true,
		"implementer":  false,
		"general":      false,
		"custom-agent": false,
	}
	for _, def := range agent.BuiltinSubagents() {
		got := def.PreferCheapModel()
		want, known := wantCheap[def.Name]
		if !known {
			t.Errorf("unexpected builtin %q PreferCheapModel=%v", def.Name, got)
			continue
		}
		if got != want {
			t.Errorf("%s PreferCheapModel = %v, want %v", def.Name, got, want)
		}
		delete(wantCheap, def.Name)
	}
	for name, want := range wantCheap {
		if !want {
			continue
		}
		t.Errorf("missing builtin sub-agent %q", name)
	}
	if (agent.Def{Name: "implementer"}).PreferCheapModel() {
		t.Error("implementer must keep the parent model")
	}
}
