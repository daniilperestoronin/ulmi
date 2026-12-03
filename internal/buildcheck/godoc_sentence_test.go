package buildcheck_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

func TestExported_HaveFullSentenceGoDoc(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	internal := filepath.Join(root, "internal")
	fset := token.NewFileSet()
	err := filepath.WalkDir(internal, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		if strings.HasSuffix(name, ".gen.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		head := data
		if len(head) > 256 {
			head = head[:256]
		}
		if strings.Contains(string(head), "Code generated") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, data, parser.ParseComments)
		if err != nil {
			t.Errorf("parse %s: %v", path, err)
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			rel = path
		}
		checkExportedGodoc(t, rel, f)
		return nil
	})
	if err != nil {
		t.Fatalf("walk internal/: %v", err)
	}
}

func TestExported_HaveFullSentenceGoDoc_WalksInternal(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "internal/buildcheck/godoc_sentence_test.go"))
	if err != nil {
		t.Fatalf("read godoc_sentence_test.go: %v", err)
	}
	src := string(data)
	if !strings.Contains(src, "filepath.WalkDir") {
		t.Fatal("TestExported_HaveFullSentenceGoDoc must walk internal/, not an allowlist")
	}
}

func checkExportedGodoc(t *testing.T, rel string, f *ast.File) {
	t.Helper()
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if !d.Name.IsExported() {
				continue
			}
			assertGodoc(t, rel, d.Name.Name, d.Doc)
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || !ts.Name.IsExported() {
					continue
				}
				doc := ts.Doc
				if doc == nil {
					doc = d.Doc
				}
				assertGodoc(t, rel, ts.Name.Name, doc)
			}
		}
	}
}

func assertGodoc(t *testing.T, rel, name string, doc *ast.CommentGroup) {
	t.Helper()
	if doc == nil {
		t.Errorf("%s: exported %s has no GoDoc", rel, name)
		return
	}
	text := strings.TrimSpace(doc.Text())
	if !strings.Contains(text, ".") {
		t.Errorf("%s: %s GoDoc is not a full sentence:\n\t%q", rel, name, text)
	}
	if !godocStartsWithName(text, name) {
		t.Errorf("%s: %s GoDoc must start with the name:\n\t%q", rel, name, text)
	}
}

func godocStartsWithName(text, name string) bool {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "─") {
			continue
		}
		return strings.HasPrefix(line, name) && (len(line) == len(name) || unicode.IsSpace(rune(line[len(name)])))
	}
	return false
}
