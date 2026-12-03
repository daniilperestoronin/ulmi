package permission

import (
	"testing"
)

func TestMatchPattern_ExactMatch(t *testing.T) {
	t.Parallel()
	cases := []struct {
		pattern string
		subject string
		want    bool
	}{
		{"rm -rf", "rm -rf", true},
		{"bash", "bash", true},
		{"foo", "bar", false},
		{"", "foo", false},
		{"foo", "", false},
	}
	for _, tc := range cases {
		got := matchPattern(tc.pattern, tc.subject)
		if got != tc.want {
			t.Errorf("matchPattern(%q, %q) = %v, want %v", tc.pattern, tc.subject, got, tc.want)
		}
	}
}

func TestMatchPattern_GlobExtension(t *testing.T) {
	t.Parallel()
	cases := []struct {
		pattern string
		subject string
		want    bool
	}{
		{"*.go", "main.go", true},
		{"*.go", "main.ts", false},
		{"*.go", "internal/tool/tool.go", true}, // basename match
		{"*.md", "README.md", true},
		{"?.go", "a.go", true},
		{"?.go", "ab.go", false},
	}
	for _, tc := range cases {
		got := matchPattern(tc.pattern, tc.subject)
		if got != tc.want {
			t.Errorf("matchPattern(%q, %q) = %v, want %v", tc.pattern, tc.subject, got, tc.want)
		}
	}
}

func TestMatchPattern_DoubleStarRecursive(t *testing.T) {
	t.Parallel()
	cases := []struct {
		pattern string
		subject string
		want    bool
	}{
		{"**/*.go", "main.go", true},
		{"**/*.go", "internal/tool/tool.go", true},
		{"**/*.go", "internal/tool/tool.ts", false},
		{"internal/**/*.go", "internal/tool/tool.go", true},
		{"internal/**/*.go", "internal/cli/app.go", true},
		{"internal/**/*.go", "main.go", false},
		{"internal/**/*.go", "vendor/lib.go", false},
	}
	for _, tc := range cases {
		got := matchPattern(tc.pattern, tc.subject)
		if got != tc.want {
			t.Errorf("matchPattern(%q, %q) = %v, want %v", tc.pattern, tc.subject, got, tc.want)
		}
	}
}

func TestMatchPattern_PrefixMatch(t *testing.T) {
	t.Parallel()
	cases := []struct {
		pattern string
		subject string
		want    bool
	}{
		{"rm -rf", "rm -rf /important/dir", true},
		{"rm -rf", "rm -rf /tmp", true},
		{"rm -rf", "echo hello", false},
		{"sudo", "sudo rm file", true},
		{"git push", "git push --force origin main", true},
		{"git push", "git pull", false},
	}
	for _, tc := range cases {
		got := matchPattern(tc.pattern, tc.subject)
		if got != tc.want {
			t.Errorf("matchPattern(%q, %q) = %v, want %v", tc.pattern, tc.subject, got, tc.want)
		}
	}
}

func TestDoubleStarMatch(t *testing.T) {
	t.Parallel()
	cases := []struct {
		pattern string
		str     string
		want    bool
	}{
		{"**", "anything", true},
		{"**", "a/b/c", true},
		{"**/*.go", "main.go", true},
		{"**/*.go", "a/b/c/main.go", true},
		{"**/*.go", "main.ts", false},
		{"src/**", "src/main.go", true},
		{"src/**", "src/a/b/c.go", true},
		{"src/**", "lib/main.go", false},
	}
	for _, tc := range cases {
		got := doubleStarMatch(tc.pattern, tc.str)
		if got != tc.want {
			t.Errorf("doubleStarMatch(%q, %q) = %v, want %v", tc.pattern, tc.str, got, tc.want)
		}
	}
}
