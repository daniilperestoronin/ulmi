//go:build !windows

package tui

import "syscall"

func interruptProcessGroup(pid int) {
	if pid <= 0 {
		return
	}
	_ = syscall.Kill(-pid, syscall.SIGINT)
}
