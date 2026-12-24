//go:build !windows

package private

import (
	"os"
	"path/filepath"
)

// Mkdir is os.Mkdir.
func Mkdir(dir string, perm os.FileMode) error { return os.Mkdir(dir, perm) }

// MkdirAll is os.MkdirAll.
func MkdirAll(dir string, perm os.FileMode) error { return os.MkdirAll(dir, perm) }

// MkdirTemp is os.MkdirTemp.
func MkdirTemp(dir, prefix string) (string, error) { return os.MkdirTemp(dir, prefix) }

// OpenFile is os.OpenFile.
func OpenFile(path string, flag int, perm os.FileMode) (*os.File, error) {
	return os.OpenFile(path, flag, perm)
}

// CreateTemp is os.CreateTemp.
func CreateTemp(dir, prefix string) (*os.File, error) { return os.CreateTemp(dir, prefix) }

// Restrict is os.Chmod, for an owner-only mode.
func Restrict(path string, perm os.FileMode) error { return os.Chmod(path, perm) }

// RestrictExisting leaves a folder made by hand as it is: what is written
// into it carries its own mode.
func RestrictExisting(string) error { return nil }

// Open is os.Open.
func Open(path string) (*os.File, error) { return os.Open(path) }

// Rename is os.Rename.
func Rename(from, to string) error { return os.Rename(from, to) }

// RealPath is the path with every link resolved.
func RealPath(path string) (string, error) { return filepath.EvalSymlinks(path) }

// SyncDir fsyncs dir so a rename or new file inside it survives a crash.
func SyncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}
