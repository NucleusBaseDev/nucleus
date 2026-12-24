package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

func TestVersion(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"version"}, &out, &out); code != 0 || strings.TrimSpace(out.String()) != version {
		t.Fatalf("version: code %d out %q", code, out.String())
	}
}

func TestUnknownCommand(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"frobnicate"}, &out, &out); code != 2 {
		t.Fatalf("code = %d", code)
	}
}

func TestServeConfigFromEnvAndFlags(t *testing.T) {
	t.Setenv("NUCLEUS_DATA_DIR", "/env/data")
	t.Setenv("NUCLEUS_LISTEN", "127.0.0.1:9000")
	t.Setenv("NUCLEUS_MEMORY_LIMIT", "256MiB")
	c, err := parseServe(nil, &bytes.Buffer{})
	if err != nil || c.dataDir != "/env/data" || c.listen != "127.0.0.1:9000" || c.memoryLimit != "256MiB" {
		t.Fatalf("env config = %+v, %v", c, err)
	}
	c, err = parseServe([]string{"--data", "/flag", "--listen", "127.0.0.1:1"}, &bytes.Buffer{})
	if err != nil || c.dataDir != "/flag" || c.listen != "127.0.0.1:1" {
		t.Fatalf("flag config = %+v, %v", c, err)
	}
}

func TestServeDefaults(t *testing.T) {
	t.Setenv("NUCLEUS_DATA_DIR", "")
	t.Setenv("NUCLEUS_LISTEN", "")
	c, err := parseServe(nil, &bytes.Buffer{})
	if err != nil || c.dataDir != "data" || c.listen != "127.0.0.1:7070" {
		t.Fatalf("defaults = %+v, %v", c, err)
	}
}

func TestParseBytes(t *testing.T) {
	cases := map[string]int64{"1024": 1024, "512MiB": 512 << 20, "1GiB": 1 << 30, "2 MB": 2e6, "10B": 10}
	for in, want := range cases {
		if got, err := parseBytes(in); err != nil || got != want {
			t.Errorf("parseBytes(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "x", "-1", "1XB"} {
		if _, err := parseBytes(bad); err == nil {
			t.Errorf("parseBytes(%q) accepted", bad)
		}
	}
}

func TestDataDirLock(t *testing.T) {
	dir := t.TempDir()
	unlock, err := lockDataDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockDataDir(dir); err == nil {
		t.Fatal("second lock succeeded")
	}
	unlock()
	unlock2, err := lockDataDir(dir)
	if err != nil {
		t.Fatalf("relock after unlock: %v", err)
	}
	unlock2()
}

func TestServeHelpExitsZero(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"serve", "-h"}, &out, &out); code != 0 {
		t.Fatalf("serve -h: code %d out %q", code, out.String())
	}
}

func TestServeRefusesLockedDataDir(t *testing.T) {
	dir := t.TempDir()
	unlock, err := lockDataDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	var out bytes.Buffer
	code := run([]string{"serve", "--data", dir, "--listen", "127.0.0.1:0"}, &out, &out)
	if code != 1 || !strings.Contains(out.String(), "is held by another nucleus process") {
		t.Fatalf("serve on locked dir: code %d out %q", code, out.String())
	}
}

func TestServeRefusesShortEnvRootPassword(t *testing.T) {
	t.Setenv("NUCLEUS_ROOT_PASSWORD", "short")
	var out bytes.Buffer
	code := run([]string{"serve", "--data", t.TempDir(), "--listen", "127.0.0.1:0"}, &out, &out)
	if code != 1 || !strings.Contains(out.String(), "NUCLEUS_ROOT_PASSWORD must be") || strings.Contains(out.String(), "NUCLEUS_SETUP_TOKEN=") {
		t.Fatalf("short env password: code %d out %q", code, out.String())
	}
	if os.Getenv("NUCLEUS_ROOT_PASSWORD") != "" {
		t.Fatal("NUCLEUS_ROOT_PASSWORD left in the environment")
	}
}

func TestVersionRetentionConfig(t *testing.T) {
	t.Setenv("NUCLEUS_VERSION_RETENTION", "")
	if _, err := parseServe(nil, &bytes.Buffer{}); err != nil {
		t.Fatalf("default: %v", err)
	}
	t.Setenv("NUCLEUS_VERSION_RETENTION", "72h")
	if _, err := parseServe(nil, &bytes.Buffer{}); err != nil {
		t.Fatalf("legacy environment: %v", err)
	}
	t.Setenv("NUCLEUS_VERSION_RETENTION", "abc")
	if _, err := parseServe([]string{"--version-retention", "72h"}, &bytes.Buffer{}); err != nil {
		t.Fatalf("legacy flag over environment: %v", err)
	}
	for _, bad := range []string{"0", "-1h", "24h", "168h", "abc"} {
		if _, err := parseServe([]string{"--version-retention", bad}, &bytes.Buffer{}); err == nil {
			t.Errorf("flag %q accepted", bad)
		}
		t.Setenv("NUCLEUS_VERSION_RETENTION", bad)
		if _, err := parseServe(nil, &bytes.Buffer{}); err == nil {
			t.Errorf("env %q accepted", bad)
		}
	}
}

// newDataDir is a data folder as serve leaves it.
func newDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	m, err := sqlite.Open(context.Background(), dir, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestBackupAndRestoreCommands(t *testing.T) {
	data := newDataDir(t)
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	if code := run([]string{"backup", "--data", data, "--out", out}, &stdout, &stderr); code != 0 {
		t.Fatalf("backup: code %d stderr %q", code, stderr.String())
	}
	set := strings.TrimSpace(stdout.String())
	if filepath.Dir(set) != out {
		t.Fatalf("backup printed %q, want a folder in %s", set, out)
	}
	if _, err := os.Stat(filepath.Join(set, sqlite.ManifestName)); err != nil {
		t.Fatal(err)
	}

	// Restore refuses while the data folder's lock is held, naming the holder.
	dst := filepath.Join(t.TempDir(), "restored")
	if err := os.Mkdir(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockDataDir(dst)
	if err != nil {
		t.Fatal(err)
	}
	// As serve leaves it: the lock held and the data folder in use.
	if err := os.WriteFile(filepath.Join(dst, "instance.db"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	code := run([]string{"restore", "--data", dst, set}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), fmt.Sprintf("held by another nucleus process (pid %d)", os.Getpid())) {
		t.Fatalf("restore while locked: code %d stderr %q", code, stderr.String())
	}
	unlock()
	lockBefore, err := os.ReadFile(filepath.Join(dst, ".lock"))
	if err != nil {
		t.Fatal(err)
	}
	stderr.Reset()
	code = run([]string{"restore", "--data", dst, set}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "restore into an empty folder") {
		t.Fatalf("restore into a used folder with .lock: code %d stderr %q", code, stderr.String())
	}
	if lockAfter, err := os.ReadFile(filepath.Join(dst, ".lock")); err != nil || !bytes.Equal(lockBefore, lockAfter) {
		t.Fatalf(".lock changed by a refused restore: %q -> %q, %v", lockBefore, lockAfter, err)
	}
	if err := os.Remove(filepath.Join(dst, "instance.db")); err != nil {
		t.Fatal(err)
	}

	// Flags may follow the set.
	stderr.Reset()
	if code := run([]string{"restore", set, "--data", dst}, &stdout, &stderr); code != 0 {
		t.Fatalf("restore: code %d stderr %q", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(dst, "instance.db")); err != nil {
		t.Fatal(err)
	}

	// A used folder is refused and left as it was (no .lock added).
	stderr.Reset()
	used := t.TempDir()
	if err := os.WriteFile(filepath.Join(used, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	code = run([]string{"restore", "--data", used, set}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "restore into an empty folder") {
		t.Fatalf("restore into a used folder: code %d stderr %q", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(used, ".lock")); err == nil {
		t.Fatal("refused restore created .lock")
	}
}

func TestBackupAndRestoreUsage(t *testing.T) {
	data := newDataDir(t)
	for _, args := range [][]string{
		{"backup", "--data", data},
		{"backup", "--data", data, "--out", t.TempDir(), "extra"},
		{"restore", "--data", t.TempDir()},
		{"restore", "--data", t.TempDir(), "a", "b"},
		{"restore", "--data", t.TempDir(), t.TempDir()}, // not a set
	} {
		var out bytes.Buffer
		if code := run(args, &out, &out); code != 1 {
			t.Errorf("%q: code %d out %q", args, code, out.String())
		}
	}
	for _, cmd := range []string{"backup", "restore"} {
		var out bytes.Buffer
		if code := run([]string{cmd, "-h"}, &out, &out); code != 0 {
			t.Errorf("%s -h: code %d", cmd, code)
		}
	}
}

// backup refuses a data folder owned by another user, so it never leaves
// -wal/-shm files that serve could not open.
func TestBackupRefusesOtherOwner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no uids on Windows: TestBackupRefusesOtherOwnerOnWindows")
	}
	if os.Getuid() == 0 {
		t.Skip("running as root: / is our own")
	}
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	code := run([]string{"backup", "--data", "/", "--out", out}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "run as the owner of / (uid 0)") {
		t.Fatalf("backup of a folder owned by root: code %d stderr %q", code, stderr.String())
	}
	if es, _ := os.ReadDir(out); len(es) != 0 {
		t.Fatalf("refused backup wrote %d entries", len(es))
	}
}

func TestIncompleteRestore(t *testing.T) {
	dir := newDataDir(t)
	if err := os.WriteFile(filepath.Join(dir, ".restoring"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"serve", "--data", dir, "--listen", "127.0.0.1:0"}, {"backup", "--data", dir, "--out", t.TempDir()}} {
		var out bytes.Buffer
		if code := run(args, &out, &out); code != 1 || !strings.Contains(out.String(), ".restoring") {
			t.Fatalf("%v: %d %s", args, code, out.String())
		}
	}
}
