package llm

import (
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRedactError_HTTP401StripsKey(t *testing.T) {
	t.Parallel()
	err := &HTTPStatusError{
		Provider: "openai",
		Code:     http.StatusUnauthorized,
		Body:     `Invalid API key provided: sk-ant-secretvalue`,
	}
	got := redactError(err)
	if strings.Contains(got, "sk-ant-secretvalue") {
		t.Fatalf("redactError leaked key: %q", got)
	}
	if !strings.Contains(got, "HTTP 401") {
		t.Errorf("redactError dropped status: %q", got)
	}
	if err.Error() == got {
		t.Fatal("Error() must keep the body; redact only the log attr")
	}
	if !strings.Contains(err.Error(), "sk-ant-secretvalue") {
		t.Fatal("HTTPStatusError.Error must still include Body for callers")
	}
}

func TestRedactString_TruncateAndPlain(t *testing.T) {
	t.Parallel()
	if got := redactString("HTTP 500: backend down"); got != "HTTP 500: backend down" {
		t.Errorf("plain = %q", got)
	}
	got := redactString(strings.Repeat("a", 300))
	if utf8.RuneCountInString(got) > redactMaxRunes+1 {
		t.Fatalf("too long: %d", utf8.RuneCountInString(got))
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("expected ellipsis, got %q", got)
	}
}
