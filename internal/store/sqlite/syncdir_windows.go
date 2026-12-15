//go:build windows

package sqlite

// syncDir: Windows refuses to fsync a directory handle ("Access is
// denied"), and NTFS journals renames and new entries itself, so there is
// nothing to do. The server runs on Windows for development only (BEN-77).
func syncDir(string) error { return nil }
