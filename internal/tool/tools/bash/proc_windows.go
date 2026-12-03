//go:build windows

package bash

import (
	"os/exec"
	"time"
)

func setFallbackProcessGroup(_ *exec.Cmd) {
	// Windows has no Setpgid; the process is killed by pid in gracefulKill.
}

// gracefulKill terminates the process, waits up to gracePeriod, then Kill.
func gracefulKill(cmd *exec.Cmd, waitDone <-chan error) error {
	if cmd.Process == nil {
		return nil
	}
	_ = cmd.Process.Kill()

	select {
	case err := <-waitDone:
		return err
	case <-time.After(gracePeriod):
		_ = cmd.Process.Kill()
		return <-waitDone
	}
}
