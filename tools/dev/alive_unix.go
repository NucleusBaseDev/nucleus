//go:build !windows

package main

import (
	"errors"
	"syscall"
)

// processAlive says whether a process with this pid exists. Signal 0 checks
// without sending; EPERM means it exists but belongs to someone else.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
