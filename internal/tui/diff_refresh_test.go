package tui

import (
	"context"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/diff"
	tuioverlay "github.com/daniilperestoronin/ulmi/internal/tui/overlay"
	"github.com/daniilperestoronin/ulmi/internal/tui/proj"
	tuiops "github.com/daniilperestoronin/ulmi/internal/tui/ui/ops"
	tuistatus "github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

func TestHandleDiffRefresh_emptySources(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	app := App{
		overlay: &overlayState{Stack: []overlayID{tuioverlay.Diff}},
		status:  tuistatus.NewStatusModel(),
		deps:    &Deps{},
		sess:    &SessionRuntime{},
	}
	app.status.Dir = dir
	app.overlay.DiffView = tuiops.NewDiffModel(diff.ViewerData{SourceIndex: 0}, dir)

	updated, cmd := handleDiffRefresh(app)
	next, ok := updated.(App)
	if !ok {
		t.Fatal("expected App model")
	}
	if !next.overlay.Showing(tuioverlay.Diff) {
		t.Fatal("expected diff overlay to stay open")
	}
	data := next.overlay.DiffView.Data()
	if len(data.Sources) != 0 {
		t.Fatalf("sources = %d; want 0", len(data.Sources))
	}
	if data.SourceIndex != 0 || len(data.Files) != 0 {
		t.Fatalf("unexpected state: %+v", data)
	}
	if cmd == nil {
		t.Fatal("expected follow-up refresh command")
	}
}

func TestBuildDiffViewerData_noChanges(t *testing.T) {
	t.Parallel()

	data := proj.BuildDiffViewerData(context.Background(), t.TempDir(), nil, nil)
	if len(data.Sources) != 0 {
		t.Fatalf("sources = %d; want 0", len(data.Sources))
	}
	if len(data.Files) != 0 {
		t.Fatalf("files = %d; want 0", len(data.Files))
	}
}
