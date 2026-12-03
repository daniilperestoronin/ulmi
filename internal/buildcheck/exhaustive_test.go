package buildcheck_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

// exhaustivePins are production switches that must list every member of a
// named enum. A new OutcomeKind / EventType / Level without a case fails CI.
var exhaustivePins = []struct {
	typeFile   string
	typeName   string
	switchFile string
	funcName   string
}{
	{"internal/tui/turn/outcome.go", "OutcomeKind", "internal/tui/turn_apply.go", "applyTurnOutcome"},
	{"internal/llm/stream.go", "EventType", "internal/tui/stream.go", "readNextToken"},
	{"internal/llm/stream.go", "EventType", "internal/llm/logging.go", "Next"},
	{"internal/llm/stream.go", "EventType", "internal/agent/completer.go", "drainStream"},
	{"internal/permission/permission.go", "Level", "internal/permission/permission.go", "String"},
	{"internal/permission/permission.go", "Level", "internal/permission/checker.go", "NewSubagentChecker"},
}

func TestExhaustive_PinnedEnumSwitches(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	for _, pin := range exhaustivePins {
		t.Run(pin.switchFile+"/"+pin.funcName, func(t *testing.T) {
			t.Parallel()
			members := enumConstNames(t, filepath.Join(root, pin.typeFile), pin.typeName)
			if len(members) == 0 {
				t.Fatalf("no const members for %s in %s", pin.typeName, pin.typeFile)
			}
			f := parseGoFile(t, filepath.Join(root, pin.switchFile))
			fn := findFunc(f, pin.funcName)
			if fn == nil {
				t.Fatalf("func %s not found in %s", pin.funcName, pin.switchFile)
			}
			sw := bestEnumSwitch(fn, members)
			if sw == nil {
				t.Fatalf("no switch on %s in %s", pin.typeName, pin.funcName)
			}
			have := map[string]bool{}
			for _, name := range sw {
				have[name] = true
			}
			for _, m := range members {
				if !have[m] {
					t.Errorf("%s switch in %s missing case %s", pin.typeName, pin.funcName, m)
				}
			}
		})
	}
}

func TestExhaustive_PinsCoverContractTypes(t *testing.T) {
	t.Parallel()
	want := map[string]bool{"OutcomeKind": false, "EventType": false, "Level": false}
	for _, pin := range exhaustivePins {
		if _, ok := want[pin.typeName]; ok {
			want[pin.typeName] = true
		}
	}
	for name, ok := range want {
		if !ok {
			t.Errorf("exhaustivePins must include %s", name)
		}
	}
}

func parseGoFile(t *testing.T, path string) *ast.File {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return f
}

func enumConstNames(t *testing.T, path, typeName string) []string {
	t.Helper()
	f := parseGoFile(t, path)
	var names []string
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		inType := false
		for _, spec := range gd.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			if vs.Type != nil {
				inType = identBase(vs.Type) == typeName
			}
			if !inType {
				continue
			}
			for _, n := range vs.Names {
				names = append(names, n.Name)
			}
		}
	}
	return names
}

func findFunc(f *ast.File, name string) *ast.FuncDecl {
	var found *ast.FuncDecl
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != name {
			continue
		}
		found = fn
		// Prefer a method/func whose body contains a switch; keep the last match
		// if several share the name (loggingIterator.Next vs others).
		if bestEnumSwitch(fn, nil) != nil || found == nil {
			found = fn
		}
	}
	return found
}

func bestEnumSwitch(fn *ast.FuncDecl, members []string) []string {
	if fn == nil || fn.Body == nil {
		return nil
	}
	want := map[string]bool{}
	for _, m := range members {
		want[m] = true
	}
	var best []string
	bestHit := -1
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		sw, ok := n.(*ast.SwitchStmt)
		if !ok || sw.Tag == nil {
			return true
		}
		var names []string
		hits := 0
		for _, stmt := range sw.Body.List {
			cc, ok := stmt.(*ast.CaseClause)
			if !ok {
				continue
			}
			for _, e := range cc.List {
				name := identBase(e)
				if name == "" {
					continue
				}
				names = append(names, name)
				if len(want) == 0 || want[name] {
					hits++
				}
			}
		}
		if hits > bestHit {
			bestHit = hits
			best = names
		}
		return true
	})
	if bestHit <= 0 && len(members) > 0 {
		return nil
	}
	return best
}

func identBase(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.SelectorExpr:
		return x.Sel.Name
	default:
		return ""
	}
}
