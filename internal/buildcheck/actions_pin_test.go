package buildcheck_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	usesLine    = regexp.MustCompile(`^\s+(?:-\s+)?uses:\s+(\S+)`)
	shaRef      = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._/-]+@[0-9a-f]{40}$`)
	versionNote = regexp.MustCompile(`#\s*v?\d`)
)

func TestGitHubActions_UsesAreSHAPinned(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	dir := filepath.Join(root, ".github", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read workflows: %v", err)
	}
	n := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || (!strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml")) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for i, line := range strings.Split(string(data), "\n") {
			m := usesLine.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			n++
			ref := m[1]
			// Local actions/workflows use the caller's commit, not a remote ref.
			if strings.HasPrefix(ref, "./") {
				if !filepath.IsLocal(ref) {
					t.Errorf("%s:%d: local uses %q escapes the repository", name, i+1, ref)
				} else if _, err := os.Stat(filepath.Join(root, ref)); err != nil {
					t.Errorf("%s:%d: local uses %q: %v", name, i+1, ref, err)
				}
				continue
			}
			if !shaRef.MatchString(ref) {
				t.Errorf("%s:%d: uses %q is not pinned to a 40-char commit SHA", name, i+1, ref)
			}
			if !versionNote.MatchString(line) {
				t.Errorf("%s:%d: SHA pin must include a version comment (e.g. # v4.4.0)", name, i+1)
			}
		}
	}
	if n == 0 {
		t.Fatal("counted 0 uses: lines; walk is broken")
	}
}

func TestCODEOWNERS_CoversAllPaths(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "CODEOWNERS"))
	if err != nil {
		t.Fatalf("read CODEOWNERS: %v", err)
	}
	if !strings.Contains(string(data), "* @daniilperestoronin") {
		t.Fatal("CODEOWNERS must assign * to the maintainer")
	}
}

func TestSECURITY_DocumentsPrivateDisclosure(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "SECURITY.md"))
	if err != nil {
		t.Fatalf("read SECURITY.md: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"Do **not** open a public GitHub issue",
		"security/advisories",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("SECURITY.md missing %q", want)
		}
	}
}

func TestScorecard_WorkflowOnMain(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), ".github", "workflows", "scorecard.yml"))
	if err != nil {
		t.Fatalf("read scorecard.yml: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"ossf/scorecard-action",
		"branches: [main, master]",
		"persist-credentials: false",
		"publish_results: true",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("scorecard.yml missing %q", want)
		}
	}
	docs, err := os.ReadFile(filepath.Join(repoRoot(t), "docs", "development.md"))
	if err != nil {
		t.Fatalf("read development.md: %v", err)
	}
	if !strings.Contains(string(docs), "Branch-Protection") {
		t.Fatal("development.md must document Branch-Protection as optional")
	}
}

func TestRelease_SBOMAndAttestation(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	gr, err := os.ReadFile(filepath.Join(root, ".goreleaser.yaml"))
	if err != nil {
		t.Fatalf("read .goreleaser.yaml: %v", err)
	}
	if !strings.Contains(string(gr), "sboms:") {
		t.Fatal(".goreleaser.yaml must declare sboms")
	}
	if strings.Contains(string(gr), "dockers:") || strings.Contains(string(gr), "docker_manifests:") {
		t.Fatal("do not publish container images until they are maintained")
	}
	rel, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatalf("read release.yml: %v", err)
	}
	text := string(rel)
	for _, want := range []string{
		"actions/attest-build-provenance",
		"attestations: write",
		"id-token: write",
		"download-syft",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("release.yml missing %q", want)
		}
	}
	docs, err := os.ReadFile(filepath.Join(root, "docs", "development.md"))
	if err != nil {
		t.Fatalf("read development.md: %v", err)
	}
	if !strings.Contains(string(docs), "gh attestation verify") {
		t.Fatal("development.md must document gh attestation verify")
	}
}
