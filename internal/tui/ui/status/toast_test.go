package status_test

import (
	"strings"
	"testing"
	"time"

	"github.com/daniilperestoronin/ulmi/internal/theme"
	"github.com/daniilperestoronin/ulmi/internal/tui/ui/status"
)

func TestToastModel_View_TwoPalettesParallel(t *testing.T) {
	t.Parallel()
	m := status.NewToast("saved", status.ToastSuccess, time.Hour)
	m.SetWidth(40)
	a := m.View(theme.Dracula)
	b := m.View(theme.Nord)
	if a == "" || b == "" {
		t.Fatal("expected visible toast")
	}
	if a == b {
		t.Fatal("two palettes must not produce identical toast views")
	}
}

func TestFormatSubagentToast_CancelledUsesCheckmark(t *testing.T) {
	t.Parallel()
	got := status.FormatSubagentToast("explore", "64cfc885", "cancelled", "")
	if !strings.HasPrefix(got, "✓ ") {
		t.Fatalf("toast = %q", got)
	}
	if strings.Contains(got, "⊘") {
		t.Fatalf("toast must not use ⊘: %q", got)
	}
}
