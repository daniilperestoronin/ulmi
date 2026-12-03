package glob

import "testing"

func FuzzDoubleStarMatch(f *testing.F) {
	f.Add("**/*.go", "internal/a.go")
	f.Add("*.go", "main.go")
	f.Add("**", "a/b/c")
	f.Add("a/**/b", "a/x/b")
	f.Add("src/*", "src/foo")

	f.Fuzz(func(_ *testing.T, pattern, path string) {
		if len(pattern) > 256 {
			pattern = pattern[:256]
		}
		if len(path) > 1024 {
			path = path[:1024]
		}
		_ = matchDoubleStarPattern(pattern, path)
	})
}
