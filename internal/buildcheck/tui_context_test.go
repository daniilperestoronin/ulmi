package buildcheck_test

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

func TestTUI_KeepsAppCtxAndStreamCtx(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	fset := token.NewFileSet()

	appPath := filepath.Join(root, "internal", "tui", "app.go")
	appFile, err := parser.ParseFile(fset, appPath, nil, 0)
	if err != nil {
		t.Fatalf("parse app.go: %v", err)
	}
	appSt := findTypeStruct(t, appFile, "App")
	foundAppCtx := false
	for _, field := range appSt.Fields.List {
		for _, n := range field.Names {
			if n.Name == "appCtx" && isContextContext(field.Type) {
				foundAppCtx = true
			}
		}
	}
	if !foundAppCtx {
		t.Fatal("App.appCtx must remain as the TEA lifetime context")
	}

	streamPath := filepath.Join(root, "internal", "tui", "turn", "stream.go")
	streamFile, err := parser.ParseFile(fset, streamPath, nil, 0)
	if err != nil {
		t.Fatalf("parse stream.go: %v", err)
	}
	st := findTypeStruct(t, streamFile, "Stream")
	foundCtx := false
	for _, field := range st.Fields.List {
		for _, n := range field.Names {
			if n.Name == "Ctx" && isContextContext(field.Type) {
				foundCtx = true
			}
		}
	}
	if !foundCtx {
		t.Fatal("turn.Stream.Ctx must remain as the tea.Cmd stream cancel scope")
	}
}
