//go:build windows

package private_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private/privatetest"
)

// Whatever the folder above allows, what this package creates is private.
func TestCreatedInAnOpenFolderIsPrivate(t *testing.T) {
	open := privatetest.OpenDir(t)
	if err := private.MkdirAll(filepath.Join(open, "a", "b"), 0o700); err != nil {
		t.Fatal(err)
	}
	// Made by other code inside it, as SQLite and autocert do: inherited.
	if err := os.Mkdir(filepath.Join(open, "a", "b", "plain"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(open, "a", "b", "plain", "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	tmp, err := private.MkdirTemp(open, "tmp-")
	if err != nil {
		t.Fatal(err)
	}
	f, err := private.CreateTemp(open, "file-")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if n := privatetest.CheckTree(t, filepath.Join(open, "a")); n != 1 {
		t.Fatalf("checked %d files", n)
	}
	privatetest.CheckPrivate(t, tmp)
	privatetest.CheckPrivate(t, f.Name())
}

func TestMkdirAllKeepsAnExistingFolder(t *testing.T) {
	open := privatetest.OpenDir(t)
	before := len(privatetest.Accounts(t, open))
	if err := private.MkdirAll(open, 0o700); err != nil {
		t.Fatal(err)
	}
	if after := len(privatetest.Accounts(t, open)); after != before {
		t.Fatalf("entries %d -> %d", before, after)
	}
	file := filepath.Join(open, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := private.MkdirAll(file, 0o700); err == nil {
		t.Fatal("a file passed for a folder")
	}
}

func TestOpenFileFollowsItsFlags(t *testing.T) {
	path := filepath.Join(privatetest.OpenDir(t), "file")
	if _, err := private.OpenFile(path, os.O_RDWR, 0o600); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("open a missing file: %v", err)
	}
	for _, text := range []string{"one", "two"} { // the second open keeps the file
		f, err := private.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString(text); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := private.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600); !errors.Is(err, os.ErrExist) {
		t.Fatalf("exclusive open of an existing file: %v", err)
	}
	if _, err := private.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600); !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("create and truncate: %v", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "two" {
		t.Fatalf("content %q %v", b, err)
	}
	privatetest.CheckPrivate(t, path)
}

func TestRestrictExistingClosesAnOpenFolder(t *testing.T) {
	open := privatetest.OpenDir(t)
	file := filepath.Join(open, "before")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := private.RestrictExisting(open); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(open, "after"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := private.Restrict(file, 0o600); err != nil {
		t.Fatal(err)
	}
	if n := privatetest.CheckTree(t, open); n != 2 {
		t.Fatalf("checked %d files", n)
	}
}

// A reader never stops a file from being replaced or deleted, as on Unix.
func TestReplaceAndRemoveWhileOpen(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "new"), filepath.Join(dir, "current")
	if err := os.WriteFile(to, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(from, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	reader, err := private.Open(to)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	if err := private.Rename(from, to); err != nil {
		t.Fatalf("replace an open file: %v", err)
	}
	if err := private.SyncDir(dir); err != nil {
		t.Fatalf("sync the folder: %v", err)
	}
	if b, err := os.ReadFile(to); err != nil || string(b) != "new" {
		t.Fatalf("after the replace: %q %v", b, err)
	}
	b := make([]byte, 3)
	if _, err := reader.Read(b); err != nil || string(b) != "old" {
		t.Fatalf("the open reader sees %q %v", b, err)
	}
	second, err := private.Open(to)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if err := os.Remove(to); err != nil {
		t.Fatalf("remove an open file: %v", err)
	}
}

func TestRealPathFollowsJunctions(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	privatetest.Junction(t, link, target)
	want, err := private.RealPath(target)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := private.RealPath(link); err != nil || got != want {
		t.Fatalf("RealPath = %q %v, want %q", got, err, want)
	}
	long := filepath.Join(target, strings.Repeat("a", 150), strings.Repeat("b", 150))
	if err := private.MkdirAll(long, 0o700); err != nil {
		t.Fatal(err)
	}
	if got, err := private.RealPath(long); err != nil || !strings.HasSuffix(got, strings.TrimPrefix(long, target)) {
		t.Fatalf("a path over 260 characters: %q %v", got, err)
	}
	if _, err := private.RealPath(filepath.Join(dir, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing path: %v", err)
	}
}
