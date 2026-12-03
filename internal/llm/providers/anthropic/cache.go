package anthropic

import "github.com/daniilperestoronin/ulmi/internal/llm"

const (
	cacheControlType    = "ephemeral"
	cacheTTLBeta        = "extended-cache-ttl-2025-04-11"
	maxCacheBreakpoints = 4
	cacheLookbackBlocks = 20
	// approxCharsPerToken is a coarse chars-per-token ratio used only to gate
	// caching on CacheConfig.MinTokens; it need not be exact.
	approxCharsPerToken = 4
)

type cacheControl struct {
	Type string `json:"type"`
	TTL  string `json:"ttl,omitempty"`
}

type systemBlock struct {
	Type         string        `json:"type"`
	Text         string        `json:"text"`
	CacheControl *cacheControl `json:"cache_control,omitempty"`
}

func newCacheControl(req *llm.Request) *cacheControl {
	if !cachingActive(req) {
		return nil
	}
	cc := &cacheControl{Type: cacheControlType}
	if ttl := req.Cache.TTLOrDefault(); ttl == llm.CacheTTL1h {
		cc.TTL = string(ttl)
	}
	return cc
}

func cacheBetaHeader(req *llm.Request) string {
	if !cachingActive(req) || req.Cache.TTLOrDefault() != llm.CacheTTL1h {
		return ""
	}
	return cacheTTLBeta
}

// cachingActive reports whether caching should apply to this request. Caching
// is skipped when the estimated prompt is below CacheConfig.MinTokens so tiny
// prefixes are not written to the cache (a write costs +25% with no reuse).
func cachingActive(req *llm.Request) bool {
	if !req.CacheEnabled() {
		return false
	}
	if req.Cache.MinTokens <= 0 {
		return true
	}
	return estimatedPromptTokens(req) >= req.Cache.MinTokens
}

func estimatedPromptTokens(req *llm.Request) int {
	chars := 0
	for _, m := range req.Messages {
		chars += len(m.Content)
		for _, tc := range m.ToolCalls {
			chars += len(tc.Name) + len(tc.Arguments)
		}
	}
	for _, t := range req.Tools {
		chars += len(t.Name) + len(t.Description) + len(t.Parameters)
	}
	return chars / approxCharsPerToken
}

func collectSystem(messages []llm.Message) []llm.Message {
	out := make([]llm.Message, 0, 1)
	for _, m := range messages {
		if m.Role == llm.RoleSystem {
			out = append(out, m)
		}
	}
	return out
}

func buildSystemField(sys []llm.Message, cc *cacheControl) any {
	if len(sys) == 0 {
		return nil
	}
	if cc == nil && len(sys) == 1 {
		return sys[0].Content
	}
	blocks := make([]systemBlock, 0, len(sys))
	for i, m := range sys {
		b := systemBlock{Type: "text", Text: m.Content}
		if shouldCacheSystem(sys, i, cc) {
			b.CacheControl = cc
		}
		blocks = append(blocks, b)
	}
	return blocks
}

func shouldCacheSystem(sys []llm.Message, i int, cc *cacheControl) bool {
	if cc == nil {
		return false
	}
	if sys[i].CacheControl != nil {
		return true
	}
	for _, m := range sys {
		if m.CacheControl != nil {
			return false
		}
	}
	return i == 0
}

func applyRequestCache(req *llm.Request, ar *anthropicRequest) {
	cc := newCacheControl(req)
	if cc == nil {
		return
	}
	used := 0
	if len(ar.Tools) > 0 {
		ar.Tools[len(ar.Tools)-1].CacheControl = cc
		used++
	}
	if ar.System != nil {
		used++
	}
	applyMessageCache(ar.Messages, req.Messages, cc, used)
}

func applyMessageCache(msgs []anthropicMessage, messages []llm.Message, cc *cacheControl, used int) {
	if len(msgs) == 0 {
		return
	}
	used = markExplicitMessageCache(msgs, messages, cc, used)
	if used >= maxCacheBreakpoints {
		return
	}
	markRollingAndLookback(msgs, cc, used)
}

func markExplicitMessageCache(msgs []anthropicMessage, messages []llm.Message, cc *cacheControl, used int) int {
	idx := -1
	for i, m := range messages {
		if m.Role == llm.RoleSystem {
			continue
		}
		idx = nextConvertedIndex(messages, i, idx)
		if m.CacheControl == nil || idx < 0 || idx >= len(msgs) {
			continue
		}
		if used >= maxCacheBreakpoints {
			return used
		}
		applyCacheToMessage(&msgs[idx], cc)
		used++
	}
	return used
}

func nextConvertedIndex(messages []llm.Message, i, idx int) int {
	if messages[i].Role == llm.RoleTool && i > 0 && messages[i-1].Role == llm.RoleTool {
		return idx
	}
	return idx + 1
}

func markRollingAndLookback(msgs []anthropicMessage, cc *cacheControl, used int) {
	stableEnd := len(msgs) - 1
	if stableEnd <= 0 {
		return
	}
	if used < maxCacheBreakpoints && stableEnd > cacheLookbackBlocks {
		applyCacheToMessage(&msgs[stableEnd-cacheLookbackBlocks], cc)
		used++
	}
	if used < maxCacheBreakpoints {
		applyCacheToMessage(&msgs[stableEnd-1], cc)
	}
}

func applyCacheToMessage(m *anthropicMessage, cc *cacheControl) {
	switch content := m.Content.(type) {
	case string:
		m.Content = []anthropicContentBlock{{
			Type:         "text",
			Text:         content,
			CacheControl: cc,
		}}
	case []anthropicContentBlock:
		if len(content) == 0 {
			return
		}
		content[len(content)-1].CacheControl = cc
		m.Content = content
	case []toolResultBlock:
		if len(content) == 0 {
			return
		}
		content[len(content)-1].CacheControl = cc
		m.Content = content
	}
}
