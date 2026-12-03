package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

// appMethodBudget is the maximum number of `func (a App)` methods allowed in
// package tui (internal/tui/*.go only: not ui/, turn/, sess/, not tests).
// TUI 9.5 phase 1 pins 12 after dispatchers left the method set (ceiling 14).
// Later work only lowers it.
const appMethodBudget = 12

// appCoordinatorCeiling is the TUI 10.0 done target for package functions
// whose first parameter is a value App (internal/tui/*.go, not tests).
const appCoordinatorCeiling = 40

// appCoordinatorRatchetStart is the live count pinned at TUI 10.0 slice 0.3.
// appCoordinatorBudget starts equal to it; later PRs only lower the budget.
const appCoordinatorRatchetStart = 256

// appCoordinatorBudget is the maximum number of package funcs in
// internal/tui/*.go (excluding tests) whose first parameter is App
// (`func …(a App` / `func …(App`). Exact match: extractors lower this
// constant; do not raise it.
const appCoordinatorBudget = 23

func TestApp_MethodBudget(t *testing.T) {
	t.Parallel()

	n := countAppMethods(t)
	if n == 0 {
		t.Fatal("counted 0 func (a App) methods; AST walk is broken")
	}
	if n > appMethodBudget {
		t.Fatalf("App has %d methods; budget is %d (rg '^func \\(a App\\)' internal/tui/*.go)", n, appMethodBudget)
	}
}

func TestApp_MethodBudget_DoesNotRiseAbovePhase0(t *testing.T) {
	t.Parallel()
	if appMethodBudget > 14 {
		t.Fatalf("TUI 9.5 phase 1 froze the budget at 12 (ceiling 14); later work only lowers it (got %d)", appMethodBudget)
	}
}

func TestApp_RemainingMethods_AreTeaModelAndChrome(t *testing.T) {
	t.Parallel()

	allowed := map[string]struct{}{
		"Init":                {},
		"Update":              {},
		"View":                {},
		"Theme":               {},
		"Context":             {},
		"relayout":            {},
		"applyTurnOutcome":    {},
		"applyPermOutcome":    {},
		"applyOverlayOutcome": {},
		"applyBashOutcome":    {},
		"applyFocusOutcome":   {},
		"applyChromeOutcome":  {},
	}
	got := listAppMethodNames(t)
	if len(got) == 0 {
		t.Fatal("counted 0 func (a App) methods; AST walk is broken")
	}
	for _, name := range got {
		if _, ok := allowed[name]; !ok {
			t.Errorf("unexpected App method %s; tea.Model, accessors, relayout, apply*Outcome only", name)
		}
	}
	if len(got) != len(allowed) {
		t.Errorf("App has %d methods %v; want exactly %d tea.Model+chrome methods", len(got), got, len(allowed))
	}
}

func TestCountAppMethodsInSrc_ValueReceiverNamedA(t *testing.T) {
	t.Parallel()

	// Pointer-receiver snippets are built at runtime so this file does not
	// contain a pointer-App method line (TestApp_HasNoPointerReceivers scans tests).
	starApp := "(" + "a *" + "App)"
	tests := []struct {
		name string
		src  string
		want int
	}{
		{
			name: "value receiver a App",
			src:  "package tui\nfunc (a App) Foo() {}\n",
			want: 1,
		},
		{
			name: "pointer receiver ignored",
			src:  "package tui\nfunc " + starApp + " Foo() {}\n",
			want: 0,
		},
		{
			name: "wrong receiver name ignored",
			src:  "package tui\nfunc (x App) Foo() {}\n",
			want: 0,
		},
		{
			name: "package function ignored",
			src:  "package tui\nfunc Foo() {}\n",
			want: 0,
		},
		{
			name: "mixed",
			src: "package tui\nfunc (a App) One() {}\nfunc (a App) Two() int { return 0 }\nfunc " +
				starApp + " Ptr() {}\nfunc (b App) Other() {}\nfunc Bare() {}\n",
			want: 2,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := countAppMethodsInSrc(t, "fixture.go", tc.src)
			if got != tc.want {
				t.Fatalf("count = %d, want %d", got, tc.want)
			}
		})
	}
}

func countAppMethods(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read tui dir: %v", err)
	}
	n := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		n += countAppMethodsInSrc(t, name, string(src))
	}
	return n
}

func countAppMethodsInSrc(t *testing.T, filename, src string) int {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", filename, err)
	}
	if file.Name.Name != "tui" {
		return 0
	}
	n := 0
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !isAppValueMethod(fn) {
			continue
		}
		n++
	}
	return n
}

// isAppValueMethod reports whether fn is `func (a App)` (value receiver named
// a). Pointer receivers and other names are not part of the method-set metric.
func isAppValueMethod(fn *ast.FuncDecl) bool {
	if fn.Recv == nil || len(fn.Recv.List) != 1 {
		return false
	}
	field := fn.Recv.List[0]
	if len(field.Names) != 1 || field.Names[0].Name != "a" {
		return false
	}
	ident, ok := field.Type.(*ast.Ident)
	return ok && ident.Name == "App"
}

func TestApp_CoordinatorBudget(t *testing.T) {
	t.Parallel()

	n := countAppCoordinatorFuncs(t)
	if n == 0 {
		t.Fatal("counted 0 package funcs with first param App; AST walk is broken")
	}
	if n != appCoordinatorBudget {
		t.Fatalf("package tui has %d funcs with first param App; budget is %d (pin the live count; later PRs only lower it)", n, appCoordinatorBudget)
	}
}

func TestApp_CoordinatorBudget_DoesNotRise(t *testing.T) {
	t.Parallel()
	if appCoordinatorBudget > appCoordinatorRatchetStart {
		t.Fatalf("appCoordinatorBudget %d must not exceed slice-0.3 ratchet start %d", appCoordinatorBudget, appCoordinatorRatchetStart)
	}
	if appCoordinatorCeiling != 40 {
		t.Fatalf("TUI 10.0 coordinator ceiling is 40 (got %d)", appCoordinatorCeiling)
	}
	if appCoordinatorBudget > appCoordinatorCeiling {
		t.Fatalf("appCoordinatorBudget %d must stay ≤ TUI 10.0 ceiling %d", appCoordinatorBudget, appCoordinatorCeiling)
	}
}

func TestCountAppCoordinatorFuncsInSrc(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  string
		want int
	}{
		{
			name: "named first param a App",
			src:  "package tui\nfunc handleX(a App) {}\n",
			want: 1,
		},
		{
			name: "unnamed first param App in AST",
			// Function declarations require names; unnamed params appear on
			// function types. Walk a synthetic FuncDecl via parse of a
			// declaration that names the param `_`.
			src:  "package tui\nfunc handleX(_ App) {}\n",
			want: 1,
		},
		{
			name: "other name still first param App",
			src:  "package tui\nfunc handleX(app App) {}\n",
			want: 1,
		},
		{
			name: "App second param ignored",
			src:  "package tui\nfunc withLogIdentity(ctx int, a App) {}\n",
			want: 0,
		},
		{
			name: "pointer App ignored",
			src:  "package tui\nfunc handleX(a *App) {}\n",
			want: 0,
		},
		{
			name: "method ignored",
			src:  "package tui\nfunc (a App) Update() {}\n",
			want: 0,
		},
		{
			name: "no params",
			src:  "package tui\nfunc handleX() {}\n",
			want: 0,
		},
		{
			name: "mixed",
			src:  "package tui\nfunc one(a App) {}\nfunc two(_ App, n int) {}\nfunc three(ctx int, a App) {}\nfunc (a App) Meth() {}\n",
			want: 2,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := countAppCoordinatorFuncsInSrc(t, "fixture.go", tc.src)
			if got != tc.want {
				t.Fatalf("count = %d, want %d", got, tc.want)
			}
		})
	}
}

func countAppCoordinatorFuncs(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read tui dir: %v", err)
	}
	n := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		n += countAppCoordinatorFuncsInSrc(t, name, string(src))
	}
	return n
}

func countAppCoordinatorFuncsInSrc(t *testing.T, filename, src string) int {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, filename, src, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", filename, err)
	}
	if file.Name.Name != "tui" {
		return 0
	}
	n := 0
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !isAppFirstParamPackageFunc(fn) {
			continue
		}
		n++
	}
	return n
}

// isAppFirstParamPackageFunc reports whether fn is a package function whose
// first parameter is a value App (`func f(a App)` or `func f(App)`).
func isAppFirstParamPackageFunc(fn *ast.FuncDecl) bool {
	if fn.Recv != nil {
		return false
	}
	if fn.Type.Params == nil || len(fn.Type.Params.List) == 0 {
		return false
	}
	ident, ok := fn.Type.Params.List[0].Type.(*ast.Ident)
	return ok && ident.Name == "App"
}

func listAppMethodNames(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read tui dir: %v", err)
	}
	var names []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		if file.Name.Name != "tui" {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isAppValueMethod(fn) {
				continue
			}
			names = append(names, fn.Name.Name)
		}
	}
	return names
}
