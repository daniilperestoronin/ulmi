package config

// EnabledOrDefault reports whether caching is on. Omitted YAML defaults to true.
func (c CacheConfig) EnabledOrDefault() bool {
	if c.Enabled == nil {
		return true
	}
	return *c.Enabled
}

// ResolveCache returns cache settings for a provider/agent.
// Precedence: llm.cache → providers.<id>.cache → agents.<name>.cache.
func (c *Config) ResolveCache(providerID, agentName string) CacheConfig {
	if c == nil {
		return CacheConfig{}
	}
	out := c.LLM.Cache
	if p, ok := c.Providers[providerID]; ok {
		out = mergeCacheConfig(out, p.Cache)
	}
	if ac, ok := c.Agents.Get(agentName); ok {
		out = mergeCacheConfig(out, ac.Cache)
	}
	return out
}

func mergeCacheConfig(dst, src CacheConfig) CacheConfig {
	if src.Enabled != nil {
		dst.Enabled = src.Enabled
	}
	if src.TTL != "" {
		dst.TTL = src.TTL
	}
	if src.MinTokens != 0 {
		dst.MinTokens = src.MinTokens
	}
	if src.Key != "" {
		dst.Key = src.Key
	}
	if src.Resource != "" {
		dst.Resource = src.Resource
	}
	return dst
}
