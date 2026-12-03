package permission

import "testing"

func FuzzMatchPattern(f *testing.F) {
	f.Add("rm -rf", "rm -rf")
	f.Add("*.go", "main.go")
	f.Add("*.go", "internal/tool/tool.go")
	f.Add("**/*.go", "internal/a/b.go")
	f.Add("rm *", "rm -rf /tmp")

	f.Fuzz(func(_ *testing.T, pattern, subject string) {
		if len(pattern) > 256 {
			pattern = pattern[:256]
		}
		if len(subject) > 1024 {
			subject = subject[:1024]
		}
		_ = matchPattern(pattern, subject)
	})
}
