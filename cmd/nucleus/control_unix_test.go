//go:build !windows

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// controlTempDir is under /tmp to keep the socket's path short.
func controlTempDir(t *testing.T, prefix string) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", prefix)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func dialTestControl(ln net.Listener) (net.Conn, error) { return net.Dial("unix", ln.Addr().String()) }

// makeControlDirUnsafe gives data a control folder that others can read.
func makeControlDirUnsafe(t *testing.T, data string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(data, controlDir), 0755); err != nil {
		t.Fatal(err)
	}
}

// serveAlone prepares a server process that stopServe can stop.
func serveAlone(*exec.Cmd) {}

func stopServe(cmd *exec.Cmd) error { return cmd.Process.Signal(syscall.SIGTERM) }

func TestControlPathsLifecycleAndLimits(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("data-owned control path applies to non-root services")
	}
	dir, _, d, limit, _ := controlEnv(t)
	var out bytes.Buffer
	if code := run([]string{"unlock-signin", "--data", dir, "root"}, &out, &out); code == 0 {
		t.Fatal("stopped server succeeded")
	}
	cdir := filepath.Join(dir, controlDir)
	if err := os.Mkdir(cdir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cdir, controlSocket)
	if err := os.WriteFile(path, []byte("do not remove"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := startControl(dir, d, limit, slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("regular file accepted")
	}
	if b, _ := os.ReadFile(path); string(b) != "do not remove" {
		t.Fatal("non-socket file changed")
	}
	_ = os.Remove(path)
	if err := os.Chmod(cdir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := startControl(dir, d, limit, slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("unsafe permissions accepted")
	}
	_ = os.Chmod(cdir, 0700)
	c, err := startControl(dir, d, limit, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	_, _ = conn.Write([]byte(strings.Repeat("x", controlMax+1) + "\n"))
	var response controlResponse
	if err := json.NewDecoder(conn).Decode(&response); err != nil || response.Error == "" {
		t.Fatalf("oversized request: %+v %v", response, err)
	}
	_ = conn.Close()
	c.Close()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("socket not removed: %v", err)
	}
	out.Reset()
	if code := run([]string{"unlock-signin", "--data", dir, "root"}, &out, &out); code == 0 {
		t.Fatal("closed server succeeded")
	}
	// A stale socket from a crashed process is removed under the data lock.
	stale, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	stale.SetUnlinkOnClose(false)
	_ = stale.Close()
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	c, err = startControl(dir, d, limit, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}

func TestControlPeerAuthorization(t *testing.T) {
	if !authorizedControlPeer(0, 1234) || !authorizedControlPeer(1234, 1234) || authorizedControlPeer(1235, 1234) {
		t.Fatal("control peer authorization incorrect")
	}
}

func TestRootControlRejectsUntrustedDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires a non-root-owned test directory")
	}
	dir, _, _, _, _ := controlEnv(t)
	old := rootControlBase
	rootControlBase = filepath.Join(dir, "fake-root-control")
	defer func() { rootControlBase = old }()
	if _, err := rootControlPath(dir, true); err == nil {
		t.Fatal("accepted a non-root-controlled parent")
	}
}

func TestUnlockLostResponseIsIndeterminate(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("data-owned control path applies to non-root services")
	}
	for _, reply := range []string{"", "{}\n", "{\"ok\":true,\"error\":\"bad\"}\n", "invalid\n"} {
		t.Run(fmt.Sprintf("reply-%q", reply), func(t *testing.T) {
			dir, _, _, _, _ := controlEnv(t)
			if err := os.Mkdir(filepath.Join(dir, controlDir), 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, controlDir, controlSocket)
			ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			if err := os.Chmod(path, 0600); err != nil {
				t.Fatal(err)
			}
			received := make(chan controlRequest, 1)
			go func() {
				conn, err := ln.Accept()
				if err != nil {
					close(received)
					return
				}
				defer conn.Close()
				var req controlRequest
				_ = json.NewDecoder(bufio.NewReader(conn)).Decode(&req)
				received <- req
				if reply != "" {
					_, _ = conn.Write([]byte(reply))
				}
			}()
			var out bytes.Buffer
			code := run([]string{"unlock-signin", "--data", dir, "root"}, &out, &out)
			req := <-received
			if code == 0 || !strings.Contains(out.String(), "outcome unknown") || req.RequestID == "" || !strings.Contains(out.String(), req.RequestID) {
				t.Fatalf("response: code %d request %+v output %s", code, req, out.String())
			}
		})
	}
}

// Keep root test sockets in a private temporary location, never /var/run.
func TestMain(m *testing.M) {
	var cleanup string
	if os.Geteuid() == 0 {
		base := os.Getenv("NUCLEUS_TEST_ROOT_CONTROL")
		if base == "" {
			var err error
			cleanup, err = os.MkdirTemp("/tmp", "nuc-root-")
			if err != nil {
				panic(err)
			}
			base = filepath.Join(cleanup, "control")
			_ = os.Setenv("NUCLEUS_TEST_ROOT_CONTROL", base)
		}
		rootControlBase = base
	}
	code := m.Run()
	if cleanup != "" {
		_ = os.RemoveAll(cleanup)
	}
	os.Exit(code)
}

func TestRootServiceWithNonRootDataOwner(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root to create a non-root-owned directory")
	}
	dir, m, d, limit, call := controlEnv(t)
	lockUser(t, call)
	if err := os.Chown(dir, 12345, -1); err != nil {
		t.Fatal(err)
	}
	c, err := startControl(dir, d, limit, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var out bytes.Buffer
	if code := run([]string{"unlock-signin", "--data", dir, "root"}, &out, &out); code != 0 {
		t.Fatalf("root recovery: %s", out.String())
	}
	if n := call(org.CmdSignIn, "root", "192.0.2.21"); n != 401 {
		t.Fatalf("username still locked: %d", n)
	}
	var count int
	err = m.Read(context.Background(), pipeline.InstanceFile(), func(q sqlite.Querier) error {
		return q.QueryRowContext(context.Background(), `SELECT count(*) FROM audit_log WHERE kind = ?`, org.AuditLocalUnlock).Scan(&count)
	})
	if err != nil || count != 1 {
		t.Fatalf("audit count: %d %v", count, err)
	}
}

func TestRootServicesHaveIndependentRecovery(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root to run root-owned services")
	}
	dirs := make([]string, 2)
	addrs := make([]string, 2)
	for i := range dirs {
		dir, err := os.MkdirTemp("/tmp", "nuc-root-serve-")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(dir) })
		dirs[i] = dir
		addrs[i], _ = startRealServe(t, dir, true)
	}
	call := func(addr string) int {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"commandId": uuid.NewV7().String(), "payload": map[string]string{"username": "root", "password": "wrong"}})
		res, err := (&http.Client{Timeout: 5 * time.Second}).Post("http://"+addr+"/api/v1/cmd/"+org.CmdSignIn, "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	for i, addr := range addrs {
		if status := call(addr); status != 429 {
			t.Fatalf("service %d should be locked, got %d", i, status)
		}
	}
	for i := range dirs {
		var out bytes.Buffer
		if code := run([]string{"unlock-signin", "--data", dirs[i], "root"}, &out, &out); code != 0 {
			t.Fatalf("unlock service %d: %s", i, out.String())
		}
		if status := call(addrs[i]); status != 401 {
			t.Fatalf("service %d should be unlocked, got %d", i, status)
		}
		if i == 0 {
			if status := call(addrs[1]); status != 429 {
				t.Fatalf("other service should remain locked, got %d", status)
			}
		}
	}
}
