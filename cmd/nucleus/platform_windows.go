//go:build windows

package main

import (
	"os"

	"golang.org/x/sys/windows"
)

// lockOffsetHigh places the lock on one byte at 2^62, far past the pid the
// .lock file holds. Windows byte-range locks are mandatory, so locking the
// pid itself would stop lockHolder reading it; a lock past the end of the
// file is allowed and conflicts the same way flock does.
const lockOffsetHigh = 1 << 30

// tryLock takes a non-blocking LockFileEx lock on f: exclusive for the
// process that owns the data folder, shared to test whether one does. Like
// flock, it is released when the file is closed.
func tryLock(f *os.File, exclusive bool) error {
	flags := uint32(windows.LOCKFILE_FAIL_IMMEDIATELY)
	if exclusive {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	ol := windows.Overlapped{OffsetHigh: lockOffsetHigh}
	return windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &ol)
}

// unlockFile drops the lock tryLock took.
func unlockFile(f *os.File) {
	ol := windows.Overlapped{OffsetHigh: lockOffsetHigh}
	_ = windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, &ol)
}
