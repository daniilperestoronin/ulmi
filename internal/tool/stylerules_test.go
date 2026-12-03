package tool_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/tool"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/edit"
	"github.com/daniilperestoronin/ulmi/internal/tool/tools/write"
)

func TestStyleRules_SharedAcrossWriteAndEdit(t *testing.T) {
	t.Parallel()
	if !strings.Contains(tool.StyleRules, "emoji") {
		t.Fatal("StyleRules should mention emoji")
	}
	for _, desc := range []string{edit.New().Description(), write.New().Description()} {
		for _, want := range []string{"Style rules:", "emoji", "README", "documentation"} {
			if !strings.Contains(desc, want) {
				t.Errorf("description missing %q", want)
			}
		}
	}
}
