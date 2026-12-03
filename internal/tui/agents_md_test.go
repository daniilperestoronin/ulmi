package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAGENTS_DocumentsAppFieldPlacement(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("AGENTS.md")
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"`App` methods may route messages",
		"Turn",
		"SessionRuntime",
		"Deps",
		"New fields on `App` need a reason",
		"New field — where it goes",
		"Layout sizes, keymap, leader mode",
		"promptHistState",
		"ToolExecEvents",
		"All `App` methods use a value receiver",
		"Forbidden",
		"## Onboarding",
		"New code: bucket vs App",
		"thin `handleX`",
		"layout, key routing, chrome-apply",
		"todo.md",
		"not a product queue",
		"tui.Option",
		"updateDispatcher",
		"keyRouter",
		"Method values are not required",
		"12 after the dispatcher extract",
		"ceiling 14",
		"applyXOutcome",
		"applyOverlayOutcome",
		"applyBashOutcome",
		"applyFocusOutcome",
		"applyChromeOutcome",
		"internal/tui/ui/",
		"TestApp_CoordinatorBudget",
		"ceiling 40",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("AGENTS.md missing placement-rule fragment %q", want)
		}
	}
	for _, bad := range []string{
		"must be method values",
		"method values of App.update",
	} {
		if strings.Contains(text, bad) {
			t.Errorf("AGENTS.md must not require dispatcher method values: %q", bad)
		}
	}
}

func TestApp_HasNoPointerReceivers(t *testing.T) {
	t.Parallel()

	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 {
				continue
			}
			star, ok := fn.Recv.List[0].Type.(*ast.StarExpr)
			if !ok {
				continue
			}
			ident, ok := star.X.(*ast.Ident)
			if ok && ident.Name == "App" {
				t.Errorf("%s: method %s has a pointer App receiver", fset.Position(fn.Pos()), fn.Name.Name)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk tui: %v", err)
	}
}
