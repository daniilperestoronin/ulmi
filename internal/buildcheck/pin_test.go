package buildcheck_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func TestFuzzCI_MakefileMatchesDevelopmentAndCI(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	docs, err := os.ReadFile(filepath.Join(root, "docs/development.md"))
	if err != nil {
		t.Fatalf("read development.md: %v", err)
	}
	ci, err := os.ReadFile(filepath.Join(root, ".github/workflows/ci.yml"))
	if err != nil {
		t.Fatalf("read ci.yml: %v", err)
	}
	mf := string(makefile)
	start := strings.Index(mf, "fuzz-ci:")
	if start < 0 {
		t.Fatal("Makefile missing fuzz-ci")
	}
	section := mf[start:]
	if i := strings.Index(section[1:], "\n# ─"); i >= 0 {
		section = section[:i+1]
	}
	if strings.Contains(section, "@latest") {
		t.Fatal("Makefile fuzz-ci must not use @latest")
	}
	if !strings.Contains(string(ci), "make fuzz-ci") {
		t.Fatal("ci.yml must contain make fuzz-ci")
	}
	dev := string(docs)
	for _, want := range []string{
		"FuzzDecodeJSONRPC",
		"FuzzParseAndMerge",
		"FuzzDoubleStarMatch",
		"FuzzMatchPattern",
		"internal/slash",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("Makefile fuzz-ci missing %q", want)
		}
		if !strings.Contains(dev, want) {
			t.Errorf("development.md missing %q", want)
		}
	}
	if !strings.Contains(section, "-fuzztime=$(FUZZ_TIME)") {
		t.Fatal("Makefile fuzz-ci must use -fuzztime=$(FUZZ_TIME)")
	}
	if !strings.Contains(dev, "-fuzztime=20s") {
		t.Fatal("development.md must document -fuzztime=20s")
	}
}

func TestFuzzCI_NoNewFuzzTargets(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	want := map[string]bool{
		filepath.Join("internal", "mcp", "fuzz_test.go") + ":FuzzDecodeJSONRPC":                     true,
		filepath.Join("internal", "mention", "fuzz_test.go") + ":FuzzParse":                         true,
		filepath.Join("internal", "tool", "tools", "patch", "fuzz_test.go") + ":FuzzParse":          true,
		filepath.Join("internal", "config", "fuzz_test.go") + ":FuzzParseAndMerge":                  true,
		filepath.Join("internal", "tool", "tools", "glob", "fuzz_test.go") + ":FuzzDoubleStarMatch": true,
		filepath.Join("internal", "permission", "fuzz_test.go") + ":FuzzMatchPattern":               true,
		filepath.Join("internal", "slash", "fuzz_test.go") + ":FuzzParse":                           true,
	}
	got := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == "vendor" || name == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if !strings.HasPrefix(line, "func Fuzz") {
				continue
			}
			name := strings.TrimPrefix(line, "func ")
			if i := strings.Index(name, "("); i >= 0 {
				name = name[:i]
			}
			got[rel+":"+name] = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("fuzz targets = %d %v, want %d %v", len(got), got, len(want), want)
	}
	for k := range want {
		if !got[k] {
			t.Errorf("missing fuzz target %s", k)
		}
	}
	for k := range got {
		if !want[k] {
			t.Errorf("unexpected fuzz target %s", k)
		}
	}
}

func TestMakefile_FuzzCI_ListsExistingTargets(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	text := string(makefile)
	if !strings.Contains(text, "fuzz-ci:") {
		t.Fatal("Makefile must define fuzz-ci")
	}
	if !strings.Contains(text, "FUZZ_TIME") {
		t.Fatal("Makefile fuzz-ci must use FUZZ_TIME")
	}
	idx := strings.Index(text, "fuzz-ci:")
	if idx < 0 {
		t.Fatal("Makefile must define fuzz-ci")
	}
	section := text[idx:]
	if i := strings.Index(section[1:], "\n# ─"); i >= 0 {
		section = section[:i+1]
	}
	if strings.Contains(section, "-race") || strings.Contains(section, "$(GOFLAGS)") {
		t.Fatal("fuzz-ci must not pass -race / GOFLAGS")
	}
	if strings.Contains(section, "@latest") {
		t.Fatal("fuzz-ci must not use @latest")
	}
	for _, want := range []string{
		"FuzzDecodeJSONRPC",
		"./internal/mcp",
		"FuzzParse",
		"./internal/mention",
		"./internal/tool/tools/patch",
		"FuzzParseAndMerge",
		"./internal/config",
		"FuzzDoubleStarMatch",
		"./internal/tool/tools/glob",
		"FuzzMatchPattern",
		"./internal/permission",
		"./internal/slash",
		"-fuzztime=$(FUZZ_TIME)",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("fuzz-ci missing %q", want)
		}
	}
}

func TestSecurity_PinnedInCIAndMakefile(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	ci, err := os.ReadFile(filepath.Join(root, ".github/workflows/ci.yml"))
	if err != nil {
		t.Fatalf("read ci.yml: %v", err)
	}
	if !strings.Contains(string(ci), "make security") {
		t.Fatal("ci.yml must contain make security")
	}
	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	if !strings.Contains(string(makefile), "make security") && !strings.Contains(string(makefile), "security:") {
		t.Fatal("Makefile must define security target")
	}
	if !strings.Contains(string(makefile), "security:") {
		t.Fatal("Makefile must define security:")
	}
}

func TestCI_RunsMakeSecurity(t *testing.T) {
	t.Parallel()
	ci, err := os.ReadFile(filepath.Join(repoRoot(t), ".github/workflows/ci.yml"))
	if err != nil {
		t.Fatalf("read ci.yml: %v", err)
	}
	text := string(ci)
	if !strings.Contains(text, "make security") {
		t.Fatal("CI must run make security")
	}
}

func TestCI_RunsFuzzCI(t *testing.T) {
	t.Parallel()
	ci, err := os.ReadFile(filepath.Join(repoRoot(t), ".github/workflows/ci.yml"))
	if err != nil {
		t.Fatalf("read ci.yml: %v", err)
	}
	text := string(ci)
	if !strings.Contains(text, "make fuzz-ci") {
		t.Fatal("CI must run make fuzz-ci")
	}
	if !strings.Contains(text, "timeout-minutes:") {
		t.Fatal("fuzz job must set timeout-minutes ≥ 5")
	}
	idx := strings.Index(text, "make fuzz-ci")
	if idx < 0 {
		t.Fatal("CI must run make fuzz-ci")
	}
	window := text[:idx]
	if idx >= 400 {
		window = text[idx-400 : idx]
	}
	if !strings.Contains(window, "ubuntu-latest") {
		t.Fatal("fuzz-ci job must run on ubuntu-latest")
	}
	if strings.Contains(window, " -race") || strings.Contains(window, "$(GOFLAGS)") {
		t.Fatal("fuzz-ci job must not pass -race")
	}
}

func TestGolangCILintVersion_PinnedInCIAndMakefile(t *testing.T) {
	t.Parallel()

	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, ".golangci-version"))
	if err != nil {
		t.Fatalf("read .golangci-version: %v", err)
	}
	ver := strings.TrimSpace(string(raw))
	if ver == "" {
		t.Fatal(".golangci-version is empty")
	}

	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	if !strings.Contains(string(makefile), ".golangci-version") {
		t.Fatal("Makefile must read GOLANGCI_LINT_VERSION from .golangci-version")
	}

	ci, err := os.ReadFile(filepath.Join(root, ".github/workflows/ci.yml"))
	if err != nil {
		t.Fatalf("read ci.yml: %v", err)
	}
	if strings.Contains(string(ci), "golangci-lint@latest") {
		t.Fatal("CI must not install golangci-lint@latest")
	}
	if !strings.Contains(string(ci), "make lint") {
		t.Fatal("CI lint job must run make lint so the pin is shared")
	}
	if !strings.Contains(string(ci), "make vendor-sync") {
		t.Fatal("CI ubuntu test job must run make vendor-sync")
	}
	if !strings.Contains(string(ci), "windows-latest") {
		t.Fatal("CI test matrix must include windows-latest")
	}
}

func TestGovulncheckVersion_PinnedInCIAndMakefile(t *testing.T) {
	t.Parallel()

	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, ".govulncheck-version"))
	if err != nil {
		t.Fatalf("read .govulncheck-version: %v", err)
	}
	ver := strings.TrimSpace(string(raw))
	if ver == "" {
		t.Fatal(".govulncheck-version is empty")
	}

	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	if !strings.Contains(string(makefile), ".govulncheck-version") {
		t.Fatal("Makefile must read GOVULNCHECK_VERSION from .govulncheck-version")
	}
	if strings.Contains(string(makefile), "govulncheck@latest") {
		t.Fatal("Makefile must not run govulncheck@latest")
	}

	ci, err := os.ReadFile(filepath.Join(root, ".github/workflows/ci.yml"))
	if err != nil {
		t.Fatalf("read ci.yml: %v", err)
	}
	if strings.Contains(string(ci), "govulncheck@latest") {
		t.Fatal("CI must not install govulncheck@latest")
	}
	if !strings.Contains(string(ci), "make govulncheck") {
		t.Fatal("CI must run make govulncheck so the pin is shared")
	}
}

func TestAGENTS_DocumentsCloseAndTaskmgrContext(t *testing.T) {
	t.Parallel()

	root := repoRoot(t)
	agents, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	text := string(agents)
	for _, want := range []string{
		"justifying comment",
		"taskmgr.Manager",
		"App.appCtx",
		"turn.Stream.Ctx",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("AGENTS.md must document %q", want)
		}
	}
	if !strings.Contains(text, "owner-fallback") && !strings.Contains(text, "owner fallback") {
		t.Error("AGENTS.md must forbid taskmgr owner-fallback Context")
	}
}

func TestAGENTS_MatchesLinterFunlenAndWrapcheck(t *testing.T) {
	t.Parallel()

	root := repoRoot(t)
	agents, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatalf("read AGENTS.md: %v", err)
	}
	cfg, err := os.ReadFile(filepath.Join(root, ".golangci.yml"))
	if err != nil {
		t.Fatalf("read .golangci.yml: %v", err)
	}
	if strings.Contains(string(agents), "under 50") {
		t.Fatal("AGENTS.md must not keep the stale 50-line funlen rule")
	}
	if !strings.Contains(string(agents), "80 lines") || !strings.Contains(string(agents), "60 statements") {
		t.Fatal("AGENTS.md must document funlen 80/60 to match .golangci.yml")
	}
	if !strings.Contains(string(cfg), "lines: 80") || !strings.Contains(string(cfg), "statements: 60") {
		t.Fatal(".golangci.yml funlen must stay 80/60")
	}
	if !strings.Contains(string(agents), "third-party") {
		t.Fatal("AGENTS.md must describe wrapcheck as third-party-boundary wrapping")
	}
	if !strings.Contains(string(cfg), "github.com/daniilperestoronin/ulmi/**") {
		t.Fatal("wrapcheck must ignore this module")
	}
}

func TestTUIAGENTS_DocumentsLayeringRules(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	agents, err := os.ReadFile(filepath.Join(root, "internal", "tui", "AGENTS.md"))
	if err != nil {
		t.Fatalf("read internal/tui/AGENTS.md: %v", err)
	}
	text := string(agents)
	for _, want := range []string{
		"Turn must not take `App`",
		"No event bus",
		"Views DTOs",
		"View(th theme.Theme)",
		"*slash.Registry",
		"Method values are not required",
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
			t.Errorf("internal/tui/AGENTS.md must document %q", want)
		}
	}

	uiAgents, err := os.ReadFile(filepath.Join(root, "internal", "tui", "ui", "AGENTS.md"))
	if err != nil {
		t.Fatalf("read internal/tui/ui/AGENTS.md: %v", err)
	}
	uiText := string(uiAgents)
	for _, want := range []string{
		"taskmgr",
		"View(th theme.Theme)",
		"slash.All",
	} {
		if !strings.Contains(uiText, want) {
			t.Errorf("internal/tui/ui/AGENTS.md must document %q", want)
		}
	}
	if strings.Contains(uiText, "single `package views`") {
		t.Error("internal/tui/ui/AGENTS.md must not document single package views")
	}
}

func TestDevelopment_DocumentsFuzzCIAndSecurityPlan(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "docs/development.md"))
	if err != nil {
		t.Fatalf("read development.md: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"make fuzz-ci",
		"-fuzztime=20s",
		"FuzzDecodeJSONRPC",
		"FuzzParseAndMerge",
		"FuzzDoubleStarMatch",
		"FuzzMatchPattern",
		"make security",
		"CommandContext",
		"internal/slash",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("development.md missing %q", want)
		}
	}
	if !strings.Contains(text, "CI runs `make fuzz-ci`") && !strings.Contains(text, "CI runs make fuzz-ci") {
		t.Error("development.md must say CI runs make fuzz-ci")
	}
	if strings.Contains(text, "informational") || strings.Contains(text, "future release") {
		t.Error("development.md must not call make security informational")
	}
	if !strings.Contains(text, "CI gate") && !strings.Contains(text, "CI blocks") {
		t.Error("development.md must say make security is a CI gate")
	}
}

func TestDevelopment_DocumentsTUIConstructor(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "docs/development.md"))
	if err != nil {
		t.Fatalf("read development.md: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"Constructing the TUI",
		"tui.New",
		"tui.Option",
		"tui.WithSlashRegistry",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("development.md TUI constructor section missing %q", want)
		}
	}
}

func TestArchitecture_DocumentsMCPCloseAndTaskmgrIdentity(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	arch, err := os.ReadFile(filepath.Join(root, "docs/architecture.md"))
	if err != nil {
		t.Fatalf("read architecture.md: %v", err)
	}
	text := string(arch)
	start := strings.Index(text, "## Observability")
	if start < 0 {
		t.Fatal("architecture.md missing ## Observability")
	}
	section := text[start:]
	if i := strings.Index(section[3:], "\n## "); i >= 0 {
		section = section[:i+3]
	}
	for _, want := range []string{
		"mcp server close failed",
		"WARN",
		"SetLogAttrs",
		"owner Context",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("Observability missing %q", want)
		}
	}
	if strings.Contains(text, "SetContext only") {
		t.Fatal("architecture.md must not document taskmgr SetContext as the identity path")
	}
}

func TestArchitecture_DocumentsProcessGlobalThemeAndSlash(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	arch, err := os.ReadFile(filepath.Join(root, "docs/architecture.md"))
	if err != nil {
		t.Fatalf("read architecture.md: %v", err)
	}
	text := string(arch)
	if !strings.Contains(text, "theme.Active()") {
		t.Fatal("architecture.md must document theme.Active() as test-only, not production paint")
	}
	if !strings.Contains(text, "View(th)") {
		t.Fatal("architecture.md must document View(th) palette injection")
	}
	if !strings.Contains(text, "*slash.Registry") && !strings.Contains(text, "`*slash.Registry`") {
		t.Fatal("architecture.md must document per-App *slash.Registry")
	}
	if strings.Contains(text, "ResetRegistry") {
		t.Fatal("architecture.md must not document deleted slash ResetRegistry")
	}
	if strings.Contains(text, "≤ 70") {
		t.Fatal("architecture.md must not keep the stale ≤ 70 App method budget")
	}
	for _, want := range []string{
		"TestApp_MethodBudget",
		"updateDispatcher",
		"keyRouter",
		"ceiling 14",
		"pointer-`App` is a non-goal",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("architecture.md TUI method-set section missing %q", want)
		}
	}
}

func TestGitignore_IgnoresCoverageArtifacts(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	text := string(data)
	for _, want := range []string{"coverage.out", "*.out", ".DS_Store"} {
		if !strings.Contains(text, want) {
			t.Errorf(".gitignore missing %q", want)
		}
	}
}

func TestConfiguration_DocumentsINFOEvents(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "docs", "configuration.md"))
	if err != nil {
		t.Fatalf("read configuration.md: %v", err)
	}
	text := string(data)
	start := strings.Index(text, "### `logging`")
	if start < 0 {
		t.Fatal("configuration.md missing ### `logging`")
	}
	section := text[start:]
	if i := strings.Index(section[4:], "\n### "); i >= 0 {
		section = section[:i+4]
	}
	for _, want := range []string{
		"turn_start",
		"llm_round",
		"llm_retry",
		"tool_done",
		"compact",
		"turn_end",
		"mcp_connect",
		"session_saved",
		"session_id",
		"turn_id",
		"call_id",
	} {
		if !strings.Contains(section, want) {
			t.Errorf("logging section missing %q", want)
		}
	}
}

func TestCHANGELOG_UnreleasedDocumentsTUILayering(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	data, err := os.ReadFile(filepath.Join(root, "CHANGELOG.md"))
	if err != nil {
		t.Fatalf("read CHANGELOG.md: %v", err)
	}
	text := string(data)
	start := strings.Index(text, "## [Unreleased]")
	if start < 0 {
		t.Fatal("CHANGELOG.md missing ## [Unreleased]")
	}
	rest := text[start+len("## [Unreleased]"):]
	end := strings.Index(rest, "\n## [")
	unreleased := rest
	if end >= 0 {
		unreleased = rest[:end]
	}
	for _, want := range []string{
		"internal/tui/turn",
		"internal/tui/sess",
		"internal/slash",
		"internal/theme",
		"no user-facing behaviour",
	} {
		if !strings.Contains(unreleased, want) {
			t.Errorf("Unreleased must document layering as documentation-only; missing %q", want)
		}
	}
}

func TestPermission_DoesNotImportMCP(t *testing.T) {
	t.Parallel()
	root := filepath.Join(repoRoot(t), "internal", "permission")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "github.com/daniilperestoronin/ulmi/internal/mcp") {
			t.Errorf("%s must not import mcp; parse mcp__server__tool locally", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk permission: %v", err)
	}
}

func TestTUI_DoesNotImportSnapshotBackends(t *testing.T) {
	t.Parallel()
	root := filepath.Join(repoRoot(t), "internal", "tui")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(data)
		if strings.Contains(text, "internal/snapshot/cas") || strings.Contains(text, "internal/snapshot/shadowgit") {
			t.Errorf("%s must not import snapshot backends; inject snapshot.OpenFunc from cli", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk tui: %v", err)
	}
}

func TestMakefile_SecurityFailsOnCommandWithoutContext(t *testing.T) {
	t.Parallel()
	makefile, err := os.ReadFile(filepath.Join(repoRoot(t), "Makefile"))
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	text := string(makefile)
	start := strings.Index(text, "Checking exec.Command")
	if start < 0 {
		t.Fatal("Makefile missing exec.Command security check")
	}
	section := text[start:]
	if i := strings.Index(section[1:], "\n# ─"); i >= 0 {
		section = section[:i+1]
	}
	if strings.Contains(section, "WARNING:") {
		t.Fatal("make security must not warn-and-pass on exec.Command without context")
	}
	if !strings.Contains(section, "ERROR:") || !strings.Contains(section, "exit 1") {
		t.Fatal("make security must exit 1 when exec.Command is used without CommandContext")
	}
}

func TestCoverThreshold_PinnedInMakefile(t *testing.T) {
	t.Parallel()

	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, ".cover-threshold"))
	if err != nil {
		t.Fatalf("read .cover-threshold: %v", err)
	}
	s := strings.TrimSpace(string(raw))
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatalf(".cover-threshold %q: %v", s, err)
	}
	if n <= 0 || n >= 100 {
		t.Fatalf(".cover-threshold = %v; want (0, 100)", n)
	}

	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	if !strings.Contains(string(makefile), ".cover-threshold") {
		t.Fatal("Makefile must read COVER_THRESHOLD from .cover-threshold")
	}
	if !strings.Contains(string(makefile), "below threshold") {
		t.Fatal("cover-ci must fail when total is below .cover-threshold")
	}
	if !strings.Contains(string(makefile), "grep -v '/snapshot'") && !strings.Contains(string(makefile), `grep -v '/snapshot'`) {
		t.Fatal("cover-ci must exclude /snapshot until GOCOVERDIR is wired")
	}

	ci, err := os.ReadFile(filepath.Join(root, ".github/workflows/ci.yml"))
	if err != nil {
		t.Fatalf("read ci.yml: %v", err)
	}
	if !strings.Contains(string(ci), "make cover-ci") {
		t.Fatal("CI ubuntu job must run make cover-ci")
	}
	if !strings.Contains(string(ci), "internal/snapshot") {
		t.Fatal("ci.yml must document that make test includes internal/snapshot with -race")
	}
}
