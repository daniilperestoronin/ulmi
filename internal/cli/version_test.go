package cli_test

import (
	"strings"
	"testing"
)

func TestVersionCmd(t *testing.T) {
	out, _, err := runCmd(t, "version")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.HasPrefix(out, "ulmi ") {
		t.Errorf("expected output to start with 'ulmi ', got %q", out)
	}
	if strings.Contains(out, "log dir:") {
		t.Errorf("plain version must not print log dir: %q", out)
	}
}

func TestVersionCmd_Verbose(t *testing.T) {
	out, _, err := runCmd(t, "version", "--verbose")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "log dir:") {
		t.Errorf("verbose missing log dir: %q", out)
	}
	if !strings.Contains(out, "log level:") {
		t.Errorf("verbose missing log level: %q", out)
	}
}
