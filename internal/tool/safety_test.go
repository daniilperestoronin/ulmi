package tool_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSafetyPolicy_MutatingToolsCallConfinePath(t *testing.T) {
	t.Parallel()

	mutating := []string{
		filepath.Join("tools", "write", "tool.go"),
		filepath.Join("tools", "edit", "tool.go"),
		filepath.Join("tools", "delete", "tool.go"),
		filepath.Join("tools", "patch", "tool.go"),
	}
	for _, rel := range mutating {
		src := readToolSource(t, rel)
		if !strings.Contains(src, "tool.ConfinePath") {
			t.Errorf("%s must call tool.ConfinePath before mutating the filesystem", rel)
		}
		if strings.Contains(src, "tool.ResolvePath") {
			t.Errorf("%s must not use ResolvePath; ConfinePath is the path gate", rel)
		}
	}
}

func TestSafetyPolicy_BashIsAskGatedNotConfined(t *testing.T) {
	t.Parallel()

	rel := filepath.Join("tools", "bash", "tool.go")
	src := readToolSource(t, rel)
	if strings.Contains(src, "tool.ConfinePath") {
		t.Errorf("%s should stay permission-Ask gated, not ConfinePath", rel)
	}
	if !strings.Contains(src, "tool.ResolvePath") {
		t.Errorf("%s should still resolve relative working_dir via ResolvePath", rel)
	}
}

func readToolSource(t *testing.T, rel string) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	path := filepath.Join(filepath.Dir(thisFile), rel)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}
