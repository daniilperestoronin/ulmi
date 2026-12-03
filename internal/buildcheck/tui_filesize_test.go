package buildcheck_test

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	uiNonTestLineLimit       = 450
	updateGoLineLimit        = 399  // strictly less than 400
	tuiLeftoverProdLineLimit = 4000 // 10.0 target 2500; later PRs only lower this
	uiPackageProdLineLimit   = 4000
)

// uiOversizeAllowlist is empty on purpose. Do not copy the Close-pin
// file list. A ui source over uiNonTestLineLimit needs a justifying
// comment at the top of that file and a relative path entry here.
var uiOversizeAllowlist = map[string]struct{}{}

func TestTUI_UINonTestSourcesStayUnderLineLimit(t *testing.T) {
	t.Parallel()
	root := filepath.Join(repoRoot(t), "internal", "tui", "ui")
	checked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return fs.SkipDir
			}
			return nil
		}
		name := d.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			rel = path
		}
		checked++
		if _, skip := uiOversizeAllowlist[filepath.ToSlash(rel)]; skip {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		n := countSourceLines(data)
		if n > uiNonTestLineLimit {
			t.Errorf("%s is %d lines; ui non-test sources must be ≤ %d", rel, n, uiNonTestLineLimit)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk ui: %v", err)
	}
	if checked == 0 {
		t.Fatal("counted 0 ui sources; walk is broken")
	}
}

func TestTUI_UpdateGoStaysUnderLineLimit(t *testing.T) {
	t.Parallel()
	path := filepath.Join(repoRoot(t), "internal", "tui", "update.go")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read update.go: %v", err)
	}
	n := countSourceLines(data)
	if n == 0 {
		t.Fatal("update.go counted 0 lines")
	}
	if n > updateGoLineLimit {
		t.Fatalf("update.go is %d lines; must stay under 400 (≤ %d)", n, updateGoLineLimit)
	}
}

func TestTUI_LeftoverProdSourcesStayUnderLineLimit(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(repoRoot(t), "internal", "tui")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read leftover tui: %v", err)
	}
	n := 0
	checked := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		checked++
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		n += countSourceLines(data)
	}
	if checked == 0 {
		t.Fatal("counted 0 leftover tui sources; walk is broken")
	}
	if n > tuiLeftoverProdLineLimit {
		t.Fatalf("internal/tui/*.go prod LOC is %d; must stay ≤ %d (10.0 target 2500)", n, tuiLeftoverProdLineLimit)
	}
}

func TestTUI_UIPackagesStayUnderProdLineLimit(t *testing.T) {
	t.Parallel()
	uiRoot := filepath.Join(repoRoot(t), "internal", "tui", "ui")
	entries, err := os.ReadDir(uiRoot)
	if err != nil {
		t.Fatalf("read ui: %v", err)
	}
	checked := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(uiRoot, e.Name())
		n := 0
		pkgEntries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		for _, f := range pkgEntries {
			name := f.Name()
			if f.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatalf("read %s: %v", name, err)
			}
			n += countSourceLines(data)
		}
		checked++
		if n > uiPackageProdLineLimit {
			t.Errorf("internal/tui/ui/%s prod LOC is %d; must stay ≤ %d", e.Name(), n, uiPackageProdLineLimit)
		}
	}
	if checked == 0 {
		t.Fatal("counted 0 ui packages; walk is broken")
	}
}

func TestCountSourceLines(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		src  string
		want int
	}{
		{name: "empty", src: "", want: 0},
		{name: "one line no nl", src: "package tui", want: 1},
		{name: "one line with nl", src: "package tui\n", want: 1},
		{name: "two lines", src: "a\nb\n", want: 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := countSourceLines([]byte(tc.src))
			if got != tc.want {
				t.Fatalf("count = %d, want %d", got, tc.want)
			}
		})
	}
}

func countSourceLines(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	n := bytes.Count(data, []byte("\n"))
	if !bytes.HasSuffix(data, []byte("\n")) {
		n++
	}
	return n
}
