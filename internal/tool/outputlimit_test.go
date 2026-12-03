package tool_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/daniilperestoronin/ulmi/internal/tool"
)

func TestLimitText_AppliesLineAndByteLimits(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		input    string
		maxLines int
		maxBytes int
		want     string
	}{
		{name: "unchanged", input: "a\nb\n", maxLines: 2, maxBytes: 10, want: "a\nb\n"},
		{name: "lines", input: "a\nb\nc\n", maxLines: 2, want: "a\nb\n"},
		{name: "bytes", input: "abcdef", maxBytes: 3, want: "abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, _ := tool.LimitText(tt.input, tt.maxLines, tt.maxBytes)
			if got != tt.want {
				t.Fatalf("LimitText() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLimitText_PreservesUTF8(t *testing.T) {
	t.Parallel()
	got, stats := tool.LimitText("абвг", 0, 5)
	if !stats.Truncated {
		t.Fatal("Truncated = false")
	}
	if !utf8.ValidString(got) {
		t.Fatalf("LimitText() returned invalid UTF-8: %q", got)
	}
}

func TestLimitHeadTail_PreservesBothEnds(t *testing.T) {
	t.Parallel()
	input := strings.Repeat("a", 100) + strings.Repeat("z", 100)
	got, stats := tool.LimitHeadTail(input, 80)
	if !stats.Truncated {
		t.Fatal("Truncated = false")
	}
	if !strings.HasPrefix(got, "a") {
		t.Fatalf("missing head: %q", got)
	}
	if !strings.HasSuffix(got, "z") {
		t.Fatalf("missing tail: %q", got)
	}
	if !strings.Contains(got, "bytes omitted") {
		t.Fatalf("missing marker: %q", got)
	}
	if len(got) > 80 {
		t.Fatalf("len(LimitHeadTail()) = %d, want <= 80", len(got))
	}
}

func TestLimitResultForModel_LimitsBashButKeepsErrors(t *testing.T) {
	t.Parallel()
	input := strings.Repeat("h", tool.DefaultBashModelOutputBytes) +
		strings.Repeat("t", tool.DefaultBashModelOutputBytes)

	limited := tool.LimitResultForModel("bash", input, false)
	if len(limited) > tool.DefaultBashModelOutputBytes {
		t.Fatalf("limited bytes = %d", len(limited))
	}
	if !strings.HasPrefix(limited, "h") || !strings.HasSuffix(limited, "t") {
		t.Fatal("limited result does not preserve head and tail")
	}
	if got := tool.LimitResultForModel("bash", input, true); got != input {
		t.Fatal("error output must remain complete")
	}
}

func TestLimitResultForModel_LimitsReadGrepListGlob(t *testing.T) {
	t.Parallel()
	input := strings.Repeat("x", tool.DefaultModelOutputBytes+4096)
	for _, name := range []string{"read", "grep", "list", "glob"} {
		got := tool.LimitResultForModel(name, input, false)
		if len(got) > tool.DefaultModelOutputBytes {
			t.Fatalf("%s limited bytes = %d", name, len(got))
		}
		if tool.LimitResultForModel(name, input, true) != input {
			t.Fatalf("%s errors must stay complete", name)
		}
	}
}
