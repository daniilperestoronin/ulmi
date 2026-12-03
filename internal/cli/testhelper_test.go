package cli_test

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/daniilperestoronin/ulmi/internal/cli"
)

// runCmd executes ulmi with the given args, capturing os.Stdout and os.Stderr.
// Returns (stdout, stderr, error).
//
// Note: this function replaces os.Stdout and os.Stderr temporarily.
// It must not be called from parallel sub-tests.
func runCmd(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	outR, outW, e := os.Pipe()
	if e != nil {
		t.Fatalf("pipe stdout: %v", e)
	}
	errR, errW, e := os.Pipe()
	if e != nil {
		t.Fatalf("pipe stderr: %v", e)
	}

	origStdout := os.Stdout
	origStderr := os.Stderr
	os.Stdout = outW
	os.Stderr = errW

	cmd := cli.NewRootCmd()
	// Fixtures in this helper are authored by the test. Trust behavior has separate tests.
	cmd.SetArgs(append([]string{"--trust-project"}, args...))
	runErr := cmd.Execute()

	// Restore and flush before reading.
	os.Stdout = origStdout
	os.Stderr = origStderr
	_ = outW.Close()
	_ = errW.Close()

	var obuf, ebuf bytes.Buffer
	io.Copy(&obuf, outR) //nolint:errcheck
	io.Copy(&ebuf, errR) //nolint:errcheck
	outR.Close()         //nolint:errcheck
	errR.Close()         //nolint:errcheck

	return obuf.String(), ebuf.String(), runErr
}
