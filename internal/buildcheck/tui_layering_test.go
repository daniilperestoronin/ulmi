package buildcheck_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const tuiModulePrefix = "github.com/daniilperestoronin/ulmi/internal/tui"

// tuiLeafDirs must not import the parent tui package or views.
// Sibling TUI leaves (syntax, keymap, …) may import each other.
// internal/slash and internal/theme are gated by TestSlash_DoesNotImportTUI
// and TestTheme_DoesNotImportTUI (cli loads them before tui.New).
var tuiLeafDirs = []string{
	"internal/tui/syntax",
	"internal/tui/keymap",
	"internal/tui/fileopener",
	"internal/tui/shell",
	"internal/tui/sess",
	"internal/tui/turn",
	"internal/tui/overlay",
	"internal/tui/perm",
	"internal/tui/bash",
	"internal/tui/focus",
	"internal/tui/chrome",
	"internal/tui/proj",
	"internal/tui/ui/kit",
	"internal/tui/ui/strip",
	"internal/tui/ui/chat",
	"internal/tui/ui/composer",
	"internal/tui/ui/status",
	"internal/tui/ui/list",
	"internal/tui/ui/ops",
}

// viewsDomainForbid is tightened as Phase 4 overlay families convert to DTOs.
// internal/config remains allowed: the permissions overlay edits
// PermissionsConfig in place (not a live engine runtime type).
var viewsDomainForbid = []string{
	"github.com/daniilperestoronin/ulmi/internal/taskmgr",
	"github.com/daniilperestoronin/ulmi/internal/mcp",
	"github.com/daniilperestoronin/ulmi/internal/session",
	"github.com/daniilperestoronin/ulmi/internal/agent",
	"github.com/daniilperestoronin/ulmi/internal/tool/tools",
	"github.com/daniilperestoronin/ulmi/internal/shellsessions",
	"github.com/daniilperestoronin/ulmi/internal/permission",
}

func TestTUILeaves_DoNotImportParentTUI(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	forbidden := []string{
		tuiModulePrefix,
		tuiModulePrefix + "/views",
	}
	for _, rel := range tuiLeafDirs {
		dir := filepath.Join(root, filepath.FromSlash(rel))
		imports := packageImports(t, dir)
		for _, imp := range imports {
			for _, bad := range forbidden {
				if imp == bad {
					t.Errorf("%s imports %q; leaves must not import parent tui or views", rel, imp)
				}
			}
		}
	}
}

func TestUIKit_DoesNotImportOtherUI(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "tui", "ui", "kit")
	self := tuiModulePrefix + "/ui/kit"
	prefix := tuiModulePrefix + "/ui/"
	for _, imp := range packageImports(t, dir) {
		if strings.HasPrefix(imp, prefix) && imp != self {
			t.Errorf("ui/kit imports %q; kit is a leaf", imp)
		}
	}
}

func TestUIStrip_DoesNotImportChat(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "tui", "ui", "strip")
	chat := tuiModulePrefix + "/ui/chat"
	for _, imp := range packageImports(t, dir) {
		if imp == chat || strings.HasPrefix(imp, chat+"/") {
			t.Errorf("ui/strip imports chat; strips are View() string only")
		}
	}
}

func TestUIChat_DoesNotImportStripOrViews(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "tui", "ui", "chat")
	forbidden := []string{
		tuiModulePrefix + "/ui/strip",
		tuiModulePrefix + "/views",
	}
	for _, imp := range packageImports(t, dir) {
		for _, bad := range forbidden {
			if imp == bad || strings.HasPrefix(imp, bad+"/") {
				t.Errorf("ui/chat imports %q; chat takes confirm as a string", imp)
			}
		}
	}
}

func TestUIComposer_ImportsKitOnlyAmongUI(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "tui", "ui", "composer")
	self := tuiModulePrefix + "/ui/composer"
	kit := tuiModulePrefix + "/ui/kit"
	prefix := tuiModulePrefix + "/ui/"
	for _, imp := range packageImports(t, dir) {
		if imp == tuiModulePrefix+"/views" {
			t.Errorf("ui/composer imports views")
		}
		if strings.HasPrefix(imp, prefix) && imp != self && imp != kit {
			t.Errorf("ui/composer imports %q; composer may import kit only among ui/*", imp)
		}
	}
}

func TestUIStatus_ImportsKitOnlyAmongUI(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "tui", "ui", "status")
	self := tuiModulePrefix + "/ui/status"
	kit := tuiModulePrefix + "/ui/kit"
	prefix := tuiModulePrefix + "/ui/"
	for _, imp := range packageImports(t, dir) {
		if imp == tuiModulePrefix+"/views" {
			t.Errorf("ui/status imports views")
		}
		if strings.HasPrefix(imp, prefix) && imp != self && imp != kit {
			t.Errorf("ui/status imports %q; status may import kit only among ui/*", imp)
		}
	}
}

func TestUIList_DoesNotImportOpsChatOrComposer(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "tui", "ui", "list")
	forbidden := []string{
		tuiModulePrefix + "/ui/ops",
		tuiModulePrefix + "/ui/chat",
		tuiModulePrefix + "/ui/composer",
		tuiModulePrefix + "/views",
	}
	for _, imp := range packageImports(t, dir) {
		for _, bad := range forbidden {
			if imp == bad || strings.HasPrefix(imp, bad+"/") {
				t.Errorf("ui/list imports %q; list must not import ops, chat, composer, or views", imp)
			}
		}
	}
}

func TestUIOps_DoesNotImportListChatOrComposer(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "tui", "ui", "ops")
	forbidden := []string{
		tuiModulePrefix + "/ui/list",
		tuiModulePrefix + "/ui/chat",
		tuiModulePrefix + "/ui/composer",
		tuiModulePrefix + "/views",
	}
	for _, imp := range packageImports(t, dir) {
		for _, bad := range forbidden {
			if imp == bad || strings.HasPrefix(imp, bad+"/") {
				t.Errorf("ui/ops imports %q; ops must not import list, chat, composer, or views", imp)
			}
		}
	}
}

func TestUIPackages_DomainImportsGated(t *testing.T) {
	t.Parallel()
	if len(viewsDomainForbid) == 0 {
		return
	}
	root := repoRoot(t)
	uiRoot := filepath.Join(root, "internal", "tui", "ui")
	entries, err := os.ReadDir(uiRoot)
	if err != nil {
		t.Fatalf("read ui: %v", err)
	}
	checked := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		rel := filepath.Join("internal", "tui", "ui", e.Name())
		dir := filepath.Join(root, rel)
		checked++
		for _, imp := range packageImports(t, dir) {
			for _, bad := range viewsDomainForbid {
				if imp == bad || strings.HasPrefix(imp, bad+"/") {
					t.Errorf("%s imports %q; forbidden by viewsDomainForbid", rel, imp)
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("counted 0 ui packages; walk is broken")
	}
}

func TestPackageImports_FindsImportSpecs(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "tui", "syntax")
	imports := packageImports(t, dir)
	want := "github.com/daniilperestoronin/ulmi/internal/theme"
	for _, imp := range imports {
		if imp == want {
			return
		}
	}
	t.Fatalf("syntax imports = %v; want %q (helper must parse import specs)", imports, want)
}

func packageImports(t *testing.T, dir string) []string {
	t.Helper()
	fset := token.NewFileSet()
	seen := make(map[string]struct{})
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != dir {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			p, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			seen[p] = struct{}{}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	out := make([]string, 0, len(seen))
	for p := range seen {
		out = append(out, p)
	}
	return out
}

func TestSlash_DoesNotImportTUI(t *testing.T) {
	t.Parallel()
	assertDirDoesNotImportTUI(t, "internal/slash")
}

func TestTheme_DoesNotImportTUI(t *testing.T) {
	t.Parallel()
	assertDirDoesNotImportTUI(t, "internal/theme")
}

func assertDirDoesNotImportTUI(t *testing.T, rel string) {
	t.Helper()
	root := repoRoot(t)
	dir := filepath.Join(root, filepath.FromSlash(rel))
	for _, imp := range packageImports(t, dir) {
		if imp == tuiModulePrefix || strings.HasPrefix(imp, tuiModulePrefix+"/") {
			t.Errorf("%s imports %q; cli must load this package without tui", rel, imp)
		}
	}
}

func TestOverlayPackage_DoesNotImportParentTUI(t *testing.T) {
	t.Parallel()
	assertDirDoesNotImportParentTUI(t, "internal/tui/overlay")
}

func TestPermPackage_DoesNotImportParentTUI(t *testing.T) {
	t.Parallel()
	assertDirDoesNotImportParentTUI(t, "internal/tui/perm")
}

func TestBashPackage_DoesNotImportParentTUI(t *testing.T) {
	t.Parallel()
	assertDirDoesNotImportParentTUI(t, "internal/tui/bash")
}

func TestFocusPackage_DoesNotImportParentTUI(t *testing.T) {
	t.Parallel()
	assertDirDoesNotImportParentTUI(t, "internal/tui/focus")
}

func TestChromePackage_DoesNotImportParentTUI(t *testing.T) {
	t.Parallel()
	assertDirDoesNotImportParentTUI(t, "internal/tui/chrome")
}

func TestProjPackage_DoesNotImportParentTUI(t *testing.T) {
	t.Parallel()
	assertDirDoesNotImportParentTUI(t, "internal/tui/proj")
}

func TestProjFiles_NoAppType(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "tui", "proj")
	fset := token.NewFileSet()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Errorf("parse %s: %v", path, err)
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			rel = path
		}
		ast.Inspect(file, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if ok && id.Name == "App" {
				t.Errorf("%s uses type App at %s; proj must not take App", rel, fset.Position(id.Pos()))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk proj: %v", err)
	}
}

func TestChromeFiles_NoAppType(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "tui", "chrome")
	fset := token.NewFileSet()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Errorf("parse %s: %v", path, err)
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			rel = path
		}
		ast.Inspect(file, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if ok && id.Name == "App" {
				t.Errorf("%s uses type App at %s; chrome must not take App", rel, fset.Position(id.Pos()))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk chrome: %v", err)
	}
}

func TestBashFiles_NoChatModel(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "tui", "bash")
	fset := token.NewFileSet()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Errorf("parse %s: %v", path, err)
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			rel = path
		}
		ast.Inspect(file, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			if id.Name == "ChatModel" {
				t.Errorf("%s uses ChatModel at %s; bash PTY chrome is a string", rel, fset.Position(id.Pos()))
			}
			if id.Name == "App" {
				t.Errorf("%s uses type App at %s; bash must not take App", rel, fset.Position(id.Pos()))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk bash: %v", err)
	}
}

func TestFocusFiles_NoAppType(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "tui", "focus")
	fset := token.NewFileSet()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Errorf("parse %s: %v", path, err)
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			rel = path
		}
		ast.Inspect(file, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if ok && id.Name == "App" {
				t.Errorf("%s uses type App at %s; focus must not take App", rel, fset.Position(id.Pos()))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk focus: %v", err)
	}
}

func assertDirDoesNotImportParentTUI(t *testing.T, rel string) {
	t.Helper()
	root := repoRoot(t)
	dir := filepath.Join(root, filepath.FromSlash(rel))
	for _, imp := range packageImports(t, dir) {
		if imp == tuiModulePrefix {
			t.Errorf("%s imports parent tui; coordinators must not import package tui", rel)
		}
	}
}

func TestTurnPackage_DoesNotImportViews(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "tui", "turn")
	forbidden := tuiModulePrefix + "/views"
	for _, imp := range packageImports(t, dir) {
		if imp == forbidden || strings.HasPrefix(imp, forbidden+"/") {
			t.Errorf("internal/tui/turn imports %q; turn must not import views", imp)
		}
	}
}

func TestTurnFiles_NoAppTypeOrViews(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	files := []string{
		"internal/tui/turn/turn.go",
		"internal/tui/turn/loop.go",
		"internal/tui/turn/tools.go",
		"internal/tui/turn/log.go",
		"internal/tui/turn/stream.go",
		"internal/tui/turn/queue.go",
		"internal/tui/turn/msgs.go",
		"internal/tui/turn/ask.go",
	}
	fset := token.NewFileSet()
	for _, rel := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", rel, err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.Ident:
				if x.Name == "App" {
					t.Errorf("%s uses type App at %s", rel, fset.Position(x.Pos()))
				}
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && id.Name == "views" {
					t.Errorf("%s uses views.%s at %s", rel, x.Sel.Name, fset.Position(x.Pos()))
				}
			}
			return true
		})
	}
}
