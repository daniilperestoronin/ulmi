package overlay_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/slash"
	"github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/composer"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/strip"
)

func TestState_CloseSlashPicker_DoesNotHideModals(t *testing.T) {
	t.Parallel()

	o := overlay.State{ShowSlashPicker: true, Stack: []overlay.ID{overlay.Help}}
	o.CloseSlashPicker()
	if o.ShowSlashPicker {
		t.Fatal("CloseSlashPicker must hide the slash picker")
	}
	if !o.Showing(overlay.Help) {
		t.Fatal("CloseSlashPicker must not hide modal overlays")
	}
}

func TestState_CloseAll_KeepsComposerPickers(t *testing.T) {
	t.Parallel()

	o := overlay.State{
		Stack:           []overlay.ID{overlay.Help, overlay.Models},
		ShowSlashPicker: true,
		ShowAtPicker:    true,
		SlashPicker:     composer.NewSlashPickerModel(),
	}
	o.OpenConfirm(strip.NewConfirmModel("bash", "echo hi", 0, 80))
	o.CloseAll()
	if o.Showing(overlay.Help) || o.Showing(overlay.Models) {
		t.Fatal("CloseAll must hide modal windows")
	}
	if !o.ShowSlashPicker || !o.ShowAtPicker {
		t.Fatal("CloseAll must not dismiss composer autocomplete pickers")
	}
	if !o.ShowConfirm {
		t.Fatal("CloseAll must not dismiss a pending confirm strip")
	}
}

func TestState_OpenHelp_StacksOverModels(t *testing.T) {
	t.Parallel()

	var o overlay.State
	o.OpenModels(list.NewModelsModel(nil, nil, ""))
	o.OpenHelp(list.NewHelpModel(nil))
	if !o.Showing(overlay.Models) {
		t.Fatal("opening help must leave models on the stack")
	}
	if !o.Showing(overlay.Help) {
		t.Fatal("OpenHelp must push help")
	}
	id, ok := o.Top()
	if !ok || id != overlay.Help {
		t.Fatalf("top = (%q, %v), want help", id, ok)
	}
	o.CloseHelp()
	id, ok = o.Top()
	if !ok || id != overlay.Models {
		t.Fatalf("after CloseHelp top = (%q, %v), want models", id, ok)
	}
}

func TestState_Showing_DerivedFromStack(t *testing.T) {
	t.Parallel()

	var o overlay.State
	o.OpenModels(list.NewModelsModel(nil, nil, ""))
	o.OpenHelp(list.NewHelpModel(nil))
	if !o.Showing(overlay.Models) || !o.Showing(overlay.Help) {
		t.Fatal("both windows must stay showing while stacked")
	}
	if o.Showing(overlay.Themes) {
		t.Fatal("unopened windows must not show")
	}
	o.CloseAll()
	if o.Showing(overlay.Help) || o.Showing(overlay.Models) || o.HasWindow() {
		t.Fatal("CloseAll must clear the window stack")
	}
}

func TestState_OpenModels_LeavesPendingConfirm(t *testing.T) {
	t.Parallel()

	var o overlay.State
	o.OpenConfirm(strip.NewConfirmModel("bash", "echo hi", 0, 80))
	o.OpenModels(list.NewModelsModel(nil, nil, ""))
	if !o.ShowConfirm {
		t.Fatal("opening a window must not dismiss pending confirm")
	}
	if !o.HasWindow() {
		t.Fatal("models must be on the window stack")
	}
}

func TestState_OpenHelpToggle(t *testing.T) {
	t.Parallel()

	var o overlay.State
	o.OpenHelp(list.NewHelpModel(nil))
	if !o.Showing(overlay.Help) {
		t.Fatal("OpenHelp must push help")
	}
	o.CloseHelp()
	if o.Showing(overlay.Help) {
		t.Fatal("CloseHelp must pop help")
	}
}

func TestState_OpenTasks(t *testing.T) {
	t.Parallel()

	var o overlay.State
	o.OpenTasks(ops.NewTasksModel(nil))
	if !o.Showing(overlay.Tasks) {
		t.Fatal("OpenTasks must push tasks")
	}
}

func TestState_OpenConfirm(t *testing.T) {
	t.Parallel()

	var o overlay.State
	o.OpenConfirm(strip.NewConfirmModel("bash", "echo hi", 0, 80))
	if !o.ShowConfirm {
		t.Fatal("OpenConfirm must set ShowConfirm")
	}
}

func TestOpenHelp_UsesLeaderAndCommands(t *testing.T) {
	t.Parallel()

	out := overlay.OpenHelp(overlay.HelpInput{
		Leader: "ctrl+x",
		Commands: []slash.Command{{
			Name:        "zzhelp",
			Description: "from input",
		}},
		Width:  80,
		Height: 24,
	})
	if out.Help == nil {
		t.Fatal("OpenHelp must return a help model")
	}
	found := false
	for _, c := range out.Help.Commands() {
		if c.Name == "zzhelp" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("help overlay must list injected /zzhelp")
	}
}

func TestNew_SeedsPickers(t *testing.T) {
	t.Parallel()

	o := overlay.New()
	if o == nil {
		t.Fatal("New must allocate State")
	}
	if o.Showing(overlay.Help) {
		t.Fatal("new overlay must not open help")
	}
}
