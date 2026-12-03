//go:build !windows

package bash

import (
	"os/exec"
	"syscall"
	"time"
)

func setFallbackProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// gracefulKill sends SIGTERM to the process group, waits up to gracePeriod
// for the process to exit, then escalates to SIGKILL.
func gracefulKill(cmd *exec.Cmd, waitDone <-chan error) error {
	if cmd.Process == nil {
		return nil
	}
	pid := cmd.Process.Pid

	_ = syscall.Kill(-pid, syscall.SIGTERM)

	select {
	case err := <-waitDone:
		return err
	case <-time.After(gracePeriod):
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		return <-waitDone
	}
}
