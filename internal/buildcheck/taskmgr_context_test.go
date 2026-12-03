package buildcheck_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

func TestTaskmgrManager_HasNoContainedContext(t *testing.T) {
	t.Parallel()
	path := filepath.Join(repoRoot(t), "internal", "taskmgr", "manager.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse manager.go: %v", err)
	}
	st := findTypeStruct(t, f, "Manager")
	for _, field := range st.Fields.List {
		if isContextContext(field.Type) {
			t.Fatal("taskmgr.Manager must not store context.Context; pass ctx on I/O methods")
		}
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "SetContext" {
			continue
		}
		t.Fatal("taskmgr.Manager must not define SetContext")
	}
}
