package overlay

import (
	"github.com/daniilperestoronin/ulmi/internal/slash"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/list"
)

// HelpInput is what OpenHelp needs from App. Overlay must not read App.
type HelpInput struct {
	Leader   string
	Commands []slash.Command
	Width    int
	Height   int
}

// OpenHelp builds the help window. App.applyOverlayOutcome writes the
// model onto State and may relayout.
func OpenHelp(in HelpInput) Outcome {
	entries := list.DefaultHelpEntries(in.Leader)
	hv := list.NewHelpModel(entries)
	hv.SetCommands(in.Commands)
	hv.SetSize(in.Width, in.Height)
	return Outcome{Help: &hv}
}
