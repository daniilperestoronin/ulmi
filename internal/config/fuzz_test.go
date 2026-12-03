package config

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func FuzzParseAndMerge(f *testing.F) {
	f.Add([]byte("model: ollama/qwen3\n"))
	f.Add([]byte(""))
	f.Add([]byte("future_feature: true\n"))
	f.Add([]byte("providers:\n  ollama:\n    base_url: http://localhost:11434\n"))
	f.Add([]byte("permissions:\n  bash: ask\n"))
	f.Add([]byte("agents:\n  max_depth: 2\n"))
	f.Add([]byte("model: [not, a, string]\n"))
	f.Add([]byte("---\nmodel: x\n"))

	f.Fuzz(func(_ *testing.T, data []byte) {
		if len(data) > 8192 {
			data = data[:8192]
		}
		data = expandEnv(data)
		_, _ = detectUnknownFields(data)
		var src Config
		if err := yaml.Unmarshal(data, &src); err != nil {
			return
		}
		dst := builtinDefaults()
		mergeInto(dst, &src)
	})
}
