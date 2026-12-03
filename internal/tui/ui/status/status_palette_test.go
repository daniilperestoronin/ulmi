package status_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStatusGoFiles_DoNotCallPaletteOrActive(t *testing.T) {
	t.Parallel()

	matches, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) == 0 {
		t.Fatal("no .go files next to this test")
	}
	for _, name := range matches {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		body, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(body), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			if strings.Contains(trimmed, "palette()") {
				t.Errorf("%s:%d still calls palette(); widgets must paint from View(th)", name, i+1)
			}
			if strings.Contains(trimmed, "theme.Active()") {
				t.Errorf("%s:%d still calls theme.Active(); widgets must paint from View(th)", name, i+1)
			}
		}
	}
}
