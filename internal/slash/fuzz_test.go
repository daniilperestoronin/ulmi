package slash_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/slash"
)

func FuzzParse(f *testing.F) {
	f.Add("/help")
	f.Add("/model ollama/qwen3")
	f.Add("help")
	f.Add("/unknown-cmd extra")
	f.Add("")

	f.Fuzz(func(_ *testing.T, text string) {
		if len(text) > 4096 {
			text = text[:4096]
		}
		r := slash.NewRegistry(nil)
		_, _ = r.Parse(text)
		_, _, _ = r.ParseWithArgs(text)
	})
}
