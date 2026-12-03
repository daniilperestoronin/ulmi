package buildcheck_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStreamIterator_NextTakesContext(t *testing.T) {
	t.Parallel()
	path := filepath.Join(repoRoot(t), "internal", "llm", "stream.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse stream.go: %v", err)
	}
	iface := findTypeInterface(t, f, "StreamIterator")
	next := findInterfaceMethod(t, iface, "Next")
	ft, ok := next.Type.(*ast.FuncType)
	if !ok {
		t.Fatal("StreamIterator.Next is not a function")
	}
	if ft.Params == nil || len(ft.Params.List) == 0 {
		t.Fatal("StreamIterator.Next has no parameters")
	}
	first := ft.Params.List[0].Type
	sel, ok := first.(*ast.SelectorExpr)
	if !ok {
		t.Fatalf("StreamIterator.Next first param type %T, want context.Context", first)
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "context" || sel.Sel.Name != "Context" {
		t.Fatalf("StreamIterator.Next first param is not context.Context")
	}
}

func TestLLM_Provider_HasNoModels(t *testing.T) {
	t.Parallel()
	path := filepath.Join(repoRoot(t), "internal", "llm", "provider.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse provider.go: %v", err)
	}
	iface := findTypeInterface(t, f, "Provider")
	for _, m := range iface.Methods.List {
		for _, ident := range m.Names {
			if ident.Name == "Models" {
				t.Fatal("llm.Provider must not have Models(); live discovery is Cataloger")
			}
		}
	}
}

func TestLLM_Stream_HasNoEventError(t *testing.T) {
	t.Parallel()
	path := filepath.Join(repoRoot(t), "internal", "llm", "stream.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse stream.go: %v", err)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		if id.Name == "EventError" {
			t.Errorf("stream.go must not define EventError; transport errors are Next's error return")
		}
		return true
	})
}

func TestLoggingIterator_HasNoContainedContext(t *testing.T) {
	t.Parallel()
	path := filepath.Join(repoRoot(t), "internal", "llm", "logging.go")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse logging.go: %v", err)
	}
	st := findTypeStruct(t, f, "loggingIterator")
	for _, field := range st.Fields.List {
		if isContextContext(field.Type) {
			t.Fatal("loggingIterator must not store context.Context; Next takes ctx")
		}
	}
}

func TestStore_OpenRequiresContext(t *testing.T) {
	t.Parallel()
	files := []string{
		filepath.Join("internal", "session", "store.go"),
		filepath.Join("internal", "prompthistory", "store.go"),
	}
	fset := token.NewFileSet()
	for _, rel := range files {
		path := filepath.Join(repoRoot(t), rel)
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name.Name != "Open" {
				continue
			}
			t.Errorf("%s must not define Open without ctx; use OpenContext", rel)
		}
	}
}

func TestConfig_DoesNotImportLLM(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(repoRoot(t), "internal", "config")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read config dir: %v", err)
	}
	const forbidden = "github.com/daniilperestoronin/ulmi/internal/llm"
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		if strings.Contains(string(data), forbidden) {
			t.Errorf("%s imports llm; convert YAML cache via llm.CacheFromConfig", e.Name())
		}
	}
}

func TestArchitecture_DocumentsLLMGateway(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "architecture.md"))
	if err != nil {
		t.Fatalf("read architecture.md: %v", err)
	}
	text := string(data)
	start := strings.Index(text, "### `internal/llm`")
	if start < 0 {
		t.Fatal("architecture.md missing LLM Gateway section")
	}
	section := text[start:]
	if i := strings.Index(section[4:], "\n### "); i >= 0 {
		section = section[:i+4]
	}
	for _, want := range []string{
		"Cataloger",
		"Next(ctx context.Context)",
		"WithHTTPClient",
		"ErrUnknownProvider",
		"OpenContext",
	} {
		if !strings.Contains(section, want) && !strings.Contains(text, want) {
			t.Errorf("architecture.md LLM gateway missing %q", want)
		}
	}
	// OpenContext is documented on the session/prompt-history sections.
	if !strings.Contains(text, "OpenContext") {
		t.Fatal("architecture.md must document OpenContext")
	}
}

func findTypeInterface(t *testing.T, f *ast.File, name string) *ast.InterfaceType {
	t.Helper()
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || ts.Name.Name != name {
				continue
			}
			iface, ok := ts.Type.(*ast.InterfaceType)
			if !ok {
				t.Fatalf("%s is not an interface", name)
			}
			return iface
		}
	}
	t.Fatalf("interface %s not found", name)
	return nil
}

func findInterfaceMethod(t *testing.T, iface *ast.InterfaceType, name string) *ast.Field {
	t.Helper()
	for _, m := range iface.Methods.List {
		for _, ident := range m.Names {
			if ident.Name == name {
				return m
			}
		}
	}
	t.Fatalf("method %s not found on interface", name)
	return nil
}

func findTypeStruct(t *testing.T, f *ast.File, name string) *ast.StructType {
	t.Helper()
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok || ts.Name.Name != name {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok {
				t.Fatalf("%s is not a struct", name)
			}
			return st
		}
	}
	t.Fatalf("struct %s not found", name)
	return nil
}

func isContextContext(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "context" && sel.Sel.Name == "Context"
}
