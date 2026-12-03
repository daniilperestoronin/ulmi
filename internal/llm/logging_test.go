package llm_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/llm"
	"github.com/daniilperestoronin/ulmi/internal/logger"
	"github.com/daniilperestoronin/ulmi/internal/logger/logtest"
)

type loggingStub struct {
	resp *llm.Response
}

func (loggingStub) ID() string          { return "stub" }
func (loggingStub) SupportsTools() bool { return false }
func (s loggingStub) Send(_ context.Context, _ *llm.Request) (*llm.Response, error) {
	return s.resp, nil
}
func (loggingStub) Stream(context.Context, *llm.Request) (llm.StreamIterator, error) {
	return nil, nil
}

func TestWithLogging_Send_LogsCacheTokens(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	p := llm.WithLogging(loggingStub{resp: &llm.Response{
		Content:    "ok",
		StopReason: "end_turn",
		Usage: llm.Usage{
			InputTokens:      100,
			OutputTokens:     20,
			CacheReadTokens:  900,
			CacheWriteTokens: 50,
		},
	}}, false)
	if _, err := p.Send(context.Background(), &llm.Request{Model: "stub/m"}); err != nil {
		t.Fatalf("Send: %v", err)
	}

	var sawCache bool
	for _, line := range bytes.Split(buf.Bytes(), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal(line, &rec); err != nil {
			t.Fatalf("unmarshal log: %v\n%s", err, line)
		}
		if rec["msg"] != "llm response" {
			continue
		}
		if rec["cache_read"] != float64(900) {
			t.Errorf("cache_read = %v, want 900", rec["cache_read"])
		}
		if rec["cache_write"] != float64(50) {
			t.Errorf("cache_write = %v, want 50", rec["cache_write"])
		}
		if rec["cache_hit_rate"] != 0.9 {
			t.Errorf("cache_hit_rate = %v, want 0.9", rec["cache_hit_rate"])
		}
		sawCache = true
	}
	if !sawCache {
		t.Fatalf("no llm response log in %s", buf.String())
	}
}

func TestWithLogging_Send_OmitsPromptBodyByDefault(t *testing.T) {
	buf := captureLLMLogs(t)
	p := llm.WithLogging(loggingStub{resp: &llm.Response{Content: "SECRET_REPLY", StopReason: "end_turn"}}, false)
	req := &llm.Request{
		Model:    "stub/m",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "SECRET_PROMPT"}},
	}
	if _, err := p.Send(t.Context(), req); err != nil {
		t.Fatalf("Send: %v", err)
	}
	raw := buf.String()
	if strings.Contains(raw, "SECRET_PROMPT") || strings.Contains(raw, "SECRET_REPLY") {
		t.Fatalf("DEBUG without log_prompts leaked body: %s", raw)
	}
	if strings.Contains(raw, "content_preview") || strings.Contains(raw, "last user message") {
		t.Fatalf("unexpected prompt fields: %s", raw)
	}
}

func TestWithLogging_Send_LogPromptsIncludesBodies(t *testing.T) {
	buf := captureLLMLogs(t)
	p := llm.WithLogging(loggingStub{resp: &llm.Response{Content: "SECRET_REPLY", StopReason: "end_turn"}}, true)
	req := &llm.Request{
		Model:    "stub/m",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "SECRET_PROMPT"}},
	}
	if _, err := p.Send(t.Context(), req); err != nil {
		t.Fatalf("Send: %v", err)
	}
	raw := buf.String()
	if !strings.Contains(raw, "SECRET_PROMPT") {
		t.Fatalf("log_prompts should include user message: %s", raw)
	}
	if !strings.Contains(raw, "SECRET_REPLY") {
		t.Fatalf("log_prompts should include content_preview: %s", raw)
	}
}

func TestWithLogging_Send_LogsLLMRoundAtInfoWithoutBody(t *testing.T) {
	buf := logtest.Capture(t)
	p := llm.WithLogging(loggingStub{resp: &llm.Response{
		Content:    "SECRET_REPLY",
		StopReason: "end_turn",
		Usage:      llm.Usage{InputTokens: 11, OutputTokens: 3},
		ToolCalls:  []llm.ToolCall{{ID: "c1", Name: "echo"}},
	}}, false)
	req := &llm.Request{Model: "stub/m", Messages: []llm.Message{{Role: llm.RoleUser, Content: "SECRET_PROMPT"}}}
	if _, err := p.Send(t.Context(), req); err != nil {
		t.Fatalf("Send: %v", err)
	}
	raw := buf.String()
	if strings.Contains(raw, "SECRET_PROMPT") || strings.Contains(raw, "SECRET_REPLY") {
		t.Fatalf("INFO llm_round leaked body: %s", raw)
	}
	rec := logtest.Find(t, logtest.Records(t, buf), logger.EventLLMRound)
	if rec["provider"] != "stub" || rec["stop_reason"] != "end_turn" {
		t.Errorf("llm_round = %v", rec)
	}
	if rec["attempts"] != float64(1) {
		t.Errorf("attempts = %v, want 1", rec["attempts"])
	}
	if rec["input_tokens"] != float64(11) || rec["tool_calls"] != float64(1) {
		t.Errorf("tokens/tools = %v", rec)
	}
	if _, ok := rec["duration_ms"].(float64); !ok {
		t.Errorf("duration_ms = %v", rec["duration_ms"])
	}
}

func captureLLMLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}
