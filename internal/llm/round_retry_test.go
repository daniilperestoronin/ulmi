package llm

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"
)

func TestWithLogging_RetryThenLLMRoundAttempts(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	fake := &fakeProvider{id: "stub", sendErr: errTransient, succeedAfter: 1}
	p := WithLogging(&RetryProvider{inner: fake, cfg: fastCfg}, false)
	if _, err := p.Send(t.Context(), &Request{Model: "stub/m"}); err != nil {
		t.Fatalf("Send: %v", err)
	}

	recs := parseSlogJSON(t, buf.Bytes())
	var retries, rounds []map[string]any
	retryIdx, roundIdx := -1, -1
	for i, rec := range recs {
		switch rec["msg"] {
		case eventLLMRetry:
			retries = append(retries, rec)
			if retryIdx < 0 {
				retryIdx = i
			}
		case eventLLMRound:
			rounds = append(rounds, rec)
			if roundIdx < 0 {
				roundIdx = i
			}
		}
	}
	if len(retries) != 1 {
		t.Fatalf("want 1 llm_retry, got %d in %s", len(retries), buf.String())
	}
	if len(rounds) != 1 {
		t.Fatalf("want 1 llm_round, got %d in %s", len(rounds), buf.String())
	}
	attempts, _ := rounds[0]["attempts"].(float64)
	if attempts < 2 {
		t.Errorf("attempts = %v, want >= 2", rounds[0]["attempts"])
	}
	if retryIdx > roundIdx {
		t.Errorf("want llm_retry before llm_round; retry=%d round=%d", retryIdx, roundIdx)
	}
}

func TestWithLogging_Send_RedactsHTTP401Body(t *testing.T) {
	const secret = "sk-ant-secretvalue"
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	err401 := &HTTPStatusError{
		Provider: "openai",
		Code:     http.StatusUnauthorized,
		Body:     "invalid api key " + secret,
	}
	p := WithLogging(&fakeProvider{id: "openai", sendErr: err401}, false)
	_, err := p.Send(t.Context(), &Request{Model: "openai/m"})
	if err == nil {
		t.Fatal("expected 401")
	}
	if !strings.Contains(err.Error(), secret) {
		t.Fatalf("returned error should keep body: %v", err)
	}
	raw := buf.String()
	if strings.Contains(raw, secret) {
		t.Fatalf("INFO log leaked 401 body: %s", raw)
	}
	var round map[string]any
	for _, rec := range parseSlogJSON(t, buf.Bytes()) {
		if rec["msg"] == eventLLMRound {
			round = rec
			break
		}
	}
	if round == nil {
		t.Fatalf("missing llm_round in %s", raw)
	}
	errAttr, _ := round["err"].(string)
	if errAttr == "" || strings.Contains(errAttr, secret) {
		t.Errorf("llm_round err = %q", round["err"])
	}
}
