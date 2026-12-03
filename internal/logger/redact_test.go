package logger_test

import (
	"strings"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/logger"
)

func TestRedact(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want string
		not  string
	}{
		{name: "empty", in: "", want: ""},
		{name: "plain", in: "HTTP 500: backend down", want: "HTTP 500: backend down"},
		{name: "bearer", in: "Authorization: Bearer sk-secret-token", not: "sk-secret-token"},
		{name: "api_key", in: `{"error":"api_key=sk-ant-abc"}`, not: "sk-ant-abc"},
		{name: "x-api-key", in: "x-api-key: sk-live-zzzz", not: "sk-live-zzzz"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := logger.Redact(tc.in)
			if tc.not != "" {
				if strings.Contains(got, tc.not) {
					t.Errorf("Redact(%q) leaked %q: %q", tc.in, tc.not, got)
				}
				return
			}
			if got != tc.want {
				t.Errorf("Redact(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestRedact_Truncates(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 300)
	got := logger.Redact(long)
	if strings.Contains(got, strings.Repeat("a", 257)) {
		t.Fatalf("expected truncation: %d runes", len([]rune(got)))
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("expected ellipsis, got %q", got)
	}
}
