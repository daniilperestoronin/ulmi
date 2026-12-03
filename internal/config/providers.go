package config

// NativeProviderIDs lists provider keys with dedicated llm.Provider implementations.
// Any other key in providers: is registered as OpenAI-compatible (base_url required).
var NativeProviderIDs = map[string]struct{}{
	"ollama":    {},
	"openai":    {},
	"anthropic": {},
	"gemini":    {},
}

// IsNativeProvider reports whether id has a dedicated provider implementation.
func IsNativeProvider(id string) bool {
	_, ok := NativeProviderIDs[id]
	return ok
}
