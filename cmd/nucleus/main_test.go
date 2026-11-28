package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"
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
	c, err := parseServe(nil, &bytes.Buffer{})
	if err != nil || c.versionRetention != 72*time.Hour {
		t.Fatalf("default = %v, %v", c.versionRetention, err)
	}
	t.Setenv("NUCLEUS_VERSION_RETENTION", "24h")
	if c, err = parseServe(nil, &bytes.Buffer{}); err != nil || c.versionRetention != 24*time.Hour {
		t.Fatalf("env = %v, %v", c.versionRetention, err)
	}
	// The flag wins, even over an invalid environment value.
	t.Setenv("NUCLEUS_VERSION_RETENTION", "abc")
	if c, err = parseServe([]string{"--version-retention", "2h"}, &bytes.Buffer{}); err != nil || c.versionRetention != 2*time.Hour {
		t.Fatalf("flag over env = %v, %v", c.versionRetention, err)
	}
	for _, bad := range []string{"0", "-1h", "abc"} {
		if _, err := parseServe([]string{"--version-retention", bad}, &bytes.Buffer{}); err == nil {
			t.Errorf("flag %q accepted", bad)
		}
		t.Setenv("NUCLEUS_VERSION_RETENTION", bad)
		if _, err := parseServe(nil, &bytes.Buffer{}); err == nil {
			t.Errorf("env %q accepted", bad)
		}
	}
}
