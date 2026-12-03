package overlay_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/slash"
	"github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

func TestState_NavSlash_SelectsCommand(t *testing.T) {
	t.Parallel()
	o := overlay.New()
	o.SlashPicker.SetMatches([]slash.Command{{Name: "help"}})
	o.OpenSlash()
	nav := o.NavSlash("enter")
	if !nav.Handled || nav.SubmitSlash != "/help" {
		t.Fatalf("nav = %+v", nav)
	}
	if o.ShowSlashPicker {
		t.Fatal("slash picker should close on select")
	}
	if !nav.Outcome.ResetInput || !nav.Outcome.Relayout {
		t.Fatal("select should reset input and relayout")
	}
}

func TestState_NavSlash_IgnoresWhenClosed(t *testing.T) {
	t.Parallel()
	o := overlay.New()
	if o.NavSlash("enter").Handled {
		t.Fatal("closed picker must not consume keys")
	}
}

func TestState_ApplyPickerMsg_ClosesModels(t *testing.T) {
	t.Parallel()
	o := overlay.New()
	o.OpenModels(list.NewModelsModel(nil, nil, ""))
	if _, ok := o.ApplyPickerMsg(list.ModelPickerClosedMsg{}); !ok {
		t.Fatal("closed msg must be handled")
	}
	if o.Showing(overlay.Models) {
		t.Fatal("models window should close")
	}
}

func TestHints_MapsTopWindow(t *testing.T) {
	t.Parallel()
	h := overlay.Hints(overlay.HintsInput{Top: overlay.Help, Width: 80})
	if !h.ShowHelp || h.ShowModels {
		t.Fatalf("hints = %+v", h)
	}
}
