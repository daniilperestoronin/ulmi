package llm

import (
	"crypto/sha256"
	"encoding/hex"
	"io"

	"github.com/daniilperestoronin/ulmi/internal/config"
)

const derivedCacheKeyLen = 16

// CacheFromConfig converts YAML cache settings into a request CacheConfig.
func CacheFromConfig(c config.CacheConfig) CacheConfig {
	ttl := CacheTTL(c.TTL)
	if ttl == "" {
		ttl = DefaultCacheTTL
	}
	return CacheConfig{
		Enabled:   c.EnabledOrDefault(),
		TTL:       ttl,
		MinTokens: c.MinTokens,
		Key:       c.Key,
		Resource:  c.Resource,
	}
}

// PromptCacheKey returns the OpenAI prompt_cache_key for r.
// Empty when caching is disabled. An explicit Cache.Key wins; otherwise a
// hash of the stable prefix (model, tools, first system message) is used so
// conversation growth does not rotate the key.
func (r *Request) PromptCacheKey() string {
	if !r.CacheEnabled() {
		return ""
	}
	if r.Cache.Key != "" {
		return r.Cache.Key
	}
	h := sha256.New()
	_, _ = io.WriteString(h, r.Model)
	for _, t := range r.Tools {
		_, _ = io.WriteString(h, t.Name)
		_, _ = h.Write(t.Parameters)
	}
	for _, m := range r.Messages {
		if m.Role != RoleSystem {
			continue
		}
		_, _ = io.WriteString(h, m.Content)
		break
	}
	return hex.EncodeToString(h.Sum(nil))[:derivedCacheKeyLen]
}
