//go:build !windows

package main

import (
	"fmt"
	"os"
	"syscall"
)

// tryLock takes a non-blocking flock on f: exclusive for the process that
// owns the data folder, shared to test whether one does.
func tryLock(f *os.File, exclusive bool) error {
	how := syscall.LOCK_SH
	if exclusive {
		how = syscall.LOCK_EX
	}
	return syscall.Flock(int(f.Fd()), how|syscall.LOCK_NB)
}

// unlockFile drops the lock tryLock took.
func unlockFile(f *os.File) { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }

// checkOwner refuses a backup run by another user than the data folder's
// owner: reading a WAL file can create its -wal and -shm side files, and
// ones owned by root would stop serve from opening it.
func checkOwner(dataDir string) error {
	st, err := os.Stat(dataDir)
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok && int(sys.Uid) != os.Getuid() {
		return fmt.Errorf("backup: run as the owner of %s (uid %d), for example with sudo -u nucleus", dataDir, sys.Uid)
	}
	return nil
}
