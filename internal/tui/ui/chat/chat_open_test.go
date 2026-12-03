package chat

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestOpenTarget_HeaderLine(t *testing.T) {
	t.Parallel()
	m := NewChatModel()
	m.SetCwd("/home/proj")
	m.SetSize(80, 24)

	diff := "--- internal/foo.go\n+++ internal/foo.go\n@@ -1,1 +1,2 @@\n line\n+added\n"
	m.AddMessage("tool", "✓ edit: internal/foo.go\n"+diff)

	if len(m.openTargets) != 1 {
		t.Fatalf("openTargets: got %d, want 1", len(m.openTargets))
	}
	got := m.openTargets[0].HeaderLine
	if got < 1 {
		t.Errorf("HeaderLine: got %d, want >= 1 (card top border)", got)
	}
	if got >= len(m.contentLines) {
		t.Fatalf("HeaderLine %d out of range (content lines: %d)", got, len(m.contentLines))
	}
	if !strings.Contains(ansi.Strip(m.contentLines[got]), fileOpenHintText) {
		t.Errorf("contentLines[%d] should contain hint", got)
	}
}
