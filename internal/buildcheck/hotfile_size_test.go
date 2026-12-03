package buildcheck_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const mcpProviderLineLimit = 450

// mcpOversizeAllowlist is empty on purpose. A non-test mcp source over
// mcpProviderLineLimit needs a justifying comment at the top of that file
// and a basename entry here (same rule as ui/*).
var mcpOversizeAllowlist = map[string]struct{}{}

// providerOversizeAllowlist is empty on purpose. Keys are paths relative
// to internal/llm/providers (e.g. openai/provider.go). Same rule as ui/*.
var providerOversizeAllowlist = map[string]struct{}{}

func TestMCP_NonTestSourcesStayUnderLineLimit(t *testing.T) {
	t.Parallel()
	n := assertGoFilesUnderLimit(t, filepath.Join(repoRoot(t), "internal", "mcp"), mcpProviderLineLimit, mcpOversizeAllowlist)
	if n == 0 {
		t.Fatal("counted 0 mcp sources; walk is broken")
	}
}

func TestLLMProviders_NonTestSourcesStayUnderLineLimit(t *testing.T) {
	t.Parallel()
	root := filepath.Join(repoRoot(t), "internal", "llm", "providers")
	matches, err := filepath.Glob(filepath.Join(root, "*", "*.go"))
	if err != nil {
		t.Fatalf("glob providers: %v", err)
	}
	checked := 0
	for _, path := range matches {
		name := filepath.Base(path)
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		checked++
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatalf("rel %s: %v", path, err)
		}
		if _, skip := providerOversizeAllowlist[rel]; skip {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		n := countSourceLines(data)
		if n > mcpProviderLineLimit {
			t.Errorf("%s is %d lines; non-test sources must be ≤ %d", rel, n, mcpProviderLineLimit)
		}
	}
	if checked == 0 {
		t.Fatal("counted 0 provider sources; walk is broken")
	}
}

func assertGoFilesUnderLimit(t *testing.T, dir string, limit int, allow map[string]struct{}) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	checked := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		checked++
		if _, skip := allow[name]; skip {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		n := countSourceLines(data)
		if n > limit {
			t.Errorf("%s is %d lines; non-test sources must be ≤ %d", name, n, limit)
		}
	}
	return checked
}
