package overlay_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tui/overlay"
)

func TestState_BlocksFileOpen(t *testing.T) {
	t.Parallel()
	o := overlay.New()
	if o.BlocksFileOpen() {
		t.Fatal("empty overlay must not block file open")
	}
	o.ShowConfirm = true
	if !o.BlocksFileOpen() {
		t.Fatal("confirm strip must block file open")
	}
}

func TestState_BlocksChatScroll(t *testing.T) {
	t.Parallel()
	o := overlay.New()
	if o.BlocksChatScroll() {
		t.Fatal("empty overlay must not block chat scroll")
	}
	o.ShowSlashPicker = true
	if !o.BlocksChatScroll() {
		t.Fatal("slash picker must block chat scroll")
	}
}
