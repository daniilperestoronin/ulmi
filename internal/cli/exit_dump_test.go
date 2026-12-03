package cli_test

import (
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/cli"
)

func TestFormatResumeHint(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		sessionID string
		want      string
	}{
		{name: "with session", sessionID: "abc123", want: "ulmi --session abc123"},
		{name: "without session", sessionID: "", want: "ulmi --continue"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := cli.FormatResumeHint(tt.sessionID); got != tt.want {
				t.Errorf("FormatResumeHint(%q): want %q, got %q", tt.sessionID, tt.want, got)
			}
		})
	}
}
