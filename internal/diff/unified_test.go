package diff_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/diff"
)

func TestBuildUnified_withHunks(t *testing.T) {
	t.Parallel()

	before := "alpha\nbeta\ngamma\n"
	after := "alpha\nBETA\ngamma\ndelta\n"
	out, adds, dels := diff.BuildUnified("file.go", before, after)
	if adds != 2 || dels != 1 {
		t.Fatalf("stats = +%d -%d; want +2 -1", adds, dels)
	}
	if !strings.Contains(out, "@@") {
		t.Fatalf("expected hunk header, got:\n%s", out)
	}
	if !strings.Contains(out, "-beta") || !strings.Contains(out, "+BETA") || !strings.Contains(out, "+delta") {
		t.Fatalf("missing expected lines:\n%s", out)
	}
}

func TestBuildUnified_emptyWhenEqual(t *testing.T) {
	t.Parallel()

	out, adds, dels := diff.BuildUnified("f.go", "same", "same")
	if out != "" || adds != 0 || dels != 0 {
		t.Fatalf("got %q +%d -%d", out, adds, dels)
	}
}

func TestTruncateDiff_limitsLines(t *testing.T) {
	t.Parallel()

	raw := strings.Repeat("line\n", 600)
	out, hidden := diff.TruncateDiff(raw, 100)
	if hidden <= 0 {
		t.Fatal("expected hidden lines")
	}
	if !strings.Contains(out, "more lines") {
		t.Fatalf("missing truncation notice: %q", out)
	}
}
