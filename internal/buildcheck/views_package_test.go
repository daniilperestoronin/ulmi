package buildcheck_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"
)

func TestTUI_ViewsDirMustNotExist(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(repoRoot(t), "internal", "tui", "views")
	_, err := os.Stat(dir)
	if err == nil {
		t.Fatal("internal/tui/views must not exist; widgets live under internal/tui/ui/")
	}
	if !os.IsNotExist(err) {
		t.Fatalf("stat views: %v", err)
	}
}

func TestTUI_KeepsKeysGoInPackageTUI(t *testing.T) {
	t.Parallel()
	path := filepath.Join(repoRoot(t), "internal", "tui", "keys.go")
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.PackageClauseOnly)
	if err != nil {
		t.Fatalf("parse keys.go: %v", err)
	}
	if file.Name.Name != "tui" {
		t.Fatalf("keys.go package %s; extract is a non-goal, keep it in package tui", file.Name.Name)
	}
}
