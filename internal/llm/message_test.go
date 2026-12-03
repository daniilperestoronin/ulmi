package llm_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/config"
	"github.com/daniilperestoronin/ulmi/internal/llm"
)

func TestMessage_JSONRoundtrip(t *testing.T) {
	t.Parallel()
	original := llm.Message{
		Role:    llm.RoleAssistant,
		Content: "Hello!",
		ToolCalls: []llm.ToolCall{
			{ID: "call_1", Name: "read", Arguments: `{"path":"/tmp/file.go"}`},
		},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var got llm.Message
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if got.Role != original.Role {
		t.Errorf("role: want %q, got %q", original.Role, got.Role)
	}
	if got.Content != original.Content {
		t.Errorf("content: want %q, got %q", original.Content, got.Content)
	}
	if len(got.ToolCalls) != 1 {
		t.Fatalf("tool_calls: want 1, got %d", len(got.ToolCalls))
	}
	if got.ToolCalls[0].Name != "read" {
		t.Errorf("tool_calls[0].name: want %q, got %q", "read", got.ToolCalls[0].Name)
	}
}

func TestToolDefinition_JSONRoundtrip(t *testing.T) {
	t.Parallel()
	schema := json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`)
	td := llm.ToolDefinition{
		Name:        "read",
		Description: "Read a file",
		Parameters:  schema,
	}

	data, err := json.Marshal(td)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var got llm.ToolDefinition
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Name != "read" {
		t.Errorf("name: want %q, got %q", "read", got.Name)
	}
	if string(got.Parameters) != string(schema) {
		t.Errorf("parameters: want %s, got %s", schema, got.Parameters)
	}
}

func TestRoles(t *testing.T) {
	t.Parallel()
	roles := []llm.Role{llm.RoleSystem, llm.RoleUser, llm.RoleAssistant, llm.RoleTool}
	for _, r := range roles {
		if r == "" {
			t.Errorf("role should not be empty")
		}
	}
}

func TestUsage_IsZero(t *testing.T) {
	t.Parallel()
	if !(llm.Usage{}).IsZero() {
		t.Error("empty Usage should be zero")
	}
	if (llm.Usage{InputTokens: 1}).IsZero() {
		t.Error("non-empty Usage should not be zero")
	}
	if (llm.Usage{CacheReadTokens: 2}).IsZero() {
		t.Error("cache-only Usage should not be zero")
	}
}

func TestUsage_Add(t *testing.T) {
	t.Parallel()
	a := llm.Usage{InputTokens: 10, OutputTokens: 5, CacheReadTokens: 100, ReasoningTokens: 2}
	b := llm.Usage{InputTokens: 3, OutputTokens: 7, CacheWriteTokens: 4}
	sum := a.Add(b)
	if sum.InputTokens != 13 || sum.OutputTokens != 12 {
		t.Errorf("in/out: got %+v", sum)
	}
	if sum.CacheReadTokens != 100 || sum.CacheWriteTokens != 4 || sum.ReasoningTokens != 2 {
		t.Errorf("cache/reasoning: got %+v", sum)
	}
	if sum.TotalTokens != 13+12+100+4 {
		t.Errorf("TotalTokens = %d, want derived sum", sum.TotalTokens)
	}
}

func TestUsage_ContextTokens(t *testing.T) {
	t.Parallel()
	u := llm.Usage{InputTokens: 40, CacheReadTokens: 60, OutputTokens: 10}
	if got := u.ContextTokens(); got != 100 {
		t.Errorf("ContextTokens = %d, want 100", got)
	}
	onlyTotal := llm.Usage{TotalTokens: 42}
	if got := onlyTotal.ContextTokens(); got != 42 {
		t.Errorf("fallback ContextTokens = %d, want 42", got)
	}
}

func TestUsage_CacheHitRate(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		u    llm.Usage
		want float64
	}{
		{name: "empty", u: llm.Usage{}, want: 0},
		{name: "fresh only", u: llm.Usage{InputTokens: 100}, want: 0},
		{name: "full hit", u: llm.Usage{CacheReadTokens: 800}, want: 1},
		{name: "90 percent", u: llm.Usage{InputTokens: 100, CacheReadTokens: 900}, want: 0.9},
		{name: "write only", u: llm.Usage{InputTokens: 50, CacheWriteTokens: 50}, want: 0},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := tt.u.CacheHitRate()
			if got != tt.want {
				t.Errorf("CacheHitRate = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCacheFromConfig(t *testing.T) {
	t.Parallel()
	off := false
	cases := []struct {
		name string
		in   config.CacheConfig
		want llm.CacheConfig
	}{
		{
			name: "defaults",
			want: llm.CacheConfig{Enabled: true, TTL: llm.DefaultCacheTTL},
		},
		{
			name: "disabled",
			in:   config.CacheConfig{Enabled: &off, TTL: "5m"},
			want: llm.CacheConfig{Enabled: false, TTL: llm.CacheTTL5m},
		},
		{
			name: "explicit",
			in:   config.CacheConfig{TTL: "1h", MinTokens: 2048, Key: "k", Resource: "r"},
			want: llm.CacheConfig{Enabled: true, TTL: llm.CacheTTL1h, MinTokens: 2048, Key: "k", Resource: "r"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := llm.CacheFromConfig(tc.in)
			if got != tc.want {
				t.Errorf("CacheFromConfig() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestCacheConfig_ZeroValueDisabled(t *testing.T) {
	t.Parallel()
	var cfg llm.CacheConfig
	if cfg.Enabled {
		t.Error("zero CacheConfig must be disabled so existing callers stay uncached")
	}
	if cfg.TTLOrDefault() != llm.DefaultCacheTTL {
		t.Errorf("TTLOrDefault = %q, want %q", cfg.TTLOrDefault(), llm.DefaultCacheTTL)
	}
}

func TestCacheConfig_TTLOrDefault(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		ttl  llm.CacheTTL
		want llm.CacheTTL
	}{
		{name: "empty", ttl: "", want: llm.DefaultCacheTTL},
		{name: "5m", ttl: llm.CacheTTL5m, want: llm.CacheTTL5m},
		{name: "1h", ttl: llm.CacheTTL1h, want: llm.CacheTTL1h},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := llm.CacheConfig{Enabled: true, TTL: tc.ttl}
			if got := cfg.TTLOrDefault(); got != tc.want {
				t.Errorf("TTLOrDefault = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRequest_CacheEnabled(t *testing.T) {
	t.Parallel()
	var req *llm.Request
	if req.CacheEnabled() {
		t.Error("nil request must not report cache enabled")
	}
	req = &llm.Request{}
	if req.CacheEnabled() {
		t.Error("zero request must not report cache enabled")
	}
	req.Cache = llm.CacheConfig{Enabled: true}
	if !req.CacheEnabled() {
		t.Error("enabled CacheConfig must report cache enabled")
	}
}

func TestRequest_PromptCacheKey(t *testing.T) {
	t.Parallel()
	req := &llm.Request{
		Model: "openai/gpt-4.1",
		Cache: llm.CacheConfig{Enabled: true},
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "stable"},
			{Role: llm.RoleUser, Content: "hi"},
		},
		Tools: []llm.ToolDefinition{{Name: "read", Parameters: json.RawMessage(`{}`)}},
	}
	key1 := req.PromptCacheKey()
	if key1 == "" {
		t.Fatal("enabled cache must produce a prompt cache key")
	}
	req.Messages = append(req.Messages, llm.Message{Role: llm.RoleAssistant, Content: "ok"})
	if got := req.PromptCacheKey(); got != key1 {
		t.Errorf("key must ignore conversation growth: %q vs %q", got, key1)
	}
	req.Cache.Key = "explicit"
	if got := req.PromptCacheKey(); got != "explicit" {
		t.Errorf("explicit Key: want explicit, got %q", got)
	}
	req.Cache.Enabled = false
	if got := req.PromptCacheKey(); got != "" {
		t.Errorf("disabled cache must omit key, got %q", got)
	}
}

func TestMessage_CacheControlJSONRoundtrip(t *testing.T) {
	t.Parallel()
	original := llm.Message{
		Role:         llm.RoleSystem,
		Content:      "stable prefix",
		CacheControl: &llm.CacheControl{TTL: llm.CacheTTL1h},
	}

	data, err := json.Marshal(original)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(data), `"cache_control"`) {
		t.Fatalf("marshaled JSON missing cache_control: %s", data)
	}

	var got llm.Message
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.CacheControl == nil {
		t.Fatal("cache_control: want pointer, got nil")
	}
	if got.CacheControl.TTL != llm.CacheTTL1h {
		t.Errorf("cache_control.ttl: want %q, got %q", llm.CacheTTL1h, got.CacheControl.TTL)
	}
}

func TestMessage_OmitsCacheControlWhenUnset(t *testing.T) {
	t.Parallel()
	data, err := json.Marshal(llm.Message{Role: llm.RoleUser, Content: "hi"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(data), "cache_control") {
		t.Errorf("zero message must omit cache_control, got %s", data)
	}
}
