package mention_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/mention"
)

func FuzzParse(f *testing.F) {
	f.Add("hello world, no mentions here")
	f.Add("@main.go tell me about this")
	f.Add(`@"path with spaces" and more`)
	f.Add("email@example.com is not a mention")
	f.Add("@")

	f.Fuzz(func(_ *testing.T, text string) {
		if len(text) > 4096 {
			text = text[:4096]
		}
		_ = mention.Parse(text)
	})
}
