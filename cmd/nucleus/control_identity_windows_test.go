//go:build windows

package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// Only CI starts the second process. Share the two pipe names, never the
// service's private data directory. Each side verifies its own token.
func TestRecoveryAcrossUsers(t *testing.T) {
	dir := os.Getenv("NUCLEUS_TEST_PIPE_DIR")
	if dir == "" {
		t.Skip("requires the disposable Windows CI fixture")
	}
	requirePipeAccount(t, os.Getenv("NUCLEUS_TEST_RUNNER_SID"), os.Getenv("NUCLEUS_TEST_PEER_SID"))
	t.Run("client", func(t *testing.T) {
		var admitted atomic.Bool
		service, err := startControlWithHook(controlTempDir(t, "service-"), nil, nil,
			slog.New(slog.DiscardHandler), func() { admitted.Store(true) })
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer service.Close() // wait for any admitted workers before checking the hook
			signalPipePeer(t, dir, "client", service.ln.Addr().String())
			waitForPipePeer(t, dir, "denied")
		}()
		if admitted.Load() {
			t.Fatal("the service admitted the other account")
		}
		t.Log("other account denied at pipe open, no request admitted")
	})
	t.Run("server", func(t *testing.T) {
		data := controlTempDir(t, "cli-")
		abs, control, err := safeControlDir(data, true)
		if err != nil {
			t.Fatal(err)
		}
		name := pipePrefix(abs) + strings.ToLower(rand.Text())
		if err := writePipeName(filepath.Join(control, controlPipeFile), name); err != nil {
			t.Fatal(err)
		}
		signalPipePeer(t, dir, "server", name)
		waitForPipePeer(t, dir, "ready")
		err = unlockSignIn([]string{"--data", data, "synthetic-test-user"}, io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "untrusted control server") {
			t.Fatalf("expected a pipe owner refusal, got %v", err)
		}
		waitForPipePeer(t, dir, "empty")
		t.Log("CLI refused the other pipe owner, 0 request bytes received")
	})
}

func requirePipeAccount(t *testing.T, want, other string) *windows.SID {
	t.Helper()
	user, err := private.CurrentUser()
	if err != nil {
		t.Fatal(err)
	}
	if !user.Equals(parseSID(t, want)) || user.Equals(parseSID(t, other)) {
		t.Fatal("expected two different Windows accounts")
	}
	return user
}

// Publish complete names by rename so the other process never reads a
// half-written name. The two test binaries also have independent timeouts.
func signalPipePeer(t *testing.T, dir, key, value string) {
	t.Helper()
	path := filepath.Join(dir, key)
	if err := os.WriteFile(path+".tmp", []byte(value), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		t.Fatal(err)
	}
}

func waitForPipePeer(t *testing.T, dir, key string) string {
	t.Helper()
	path := filepath.Join(dir, key)
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		data, err := os.ReadFile(path)
		if err == nil {
			return string(data)
		}
		if !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", key)
	return ""
}

// The CI script runs this test binary a second time as a standard user.
func TestRecoveryPeerProcess(t *testing.T) {
	args := os.Args
	if len(args) < 5 || args[len(args)-4] != "--" {
		t.Skip("subprocess only")
	}
	dir, peer, runner := args[len(args)-3], args[len(args)-2], args[len(args)-1]
	user := requirePipeAccount(t, peer, runner)
	conn, err := dialPipe(waitForPipePeer(t, dir, "client"), time.Now().Add(controlTimeout))
	if err == nil {
		defer conn.Close()
		t.Fatal("another account opened the service pipe")
	}
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Fatalf("expected access denied, got %v", err)
	}
	signalPipePeer(t, dir, "denied", "access denied")
	observeRecoveryPipe(t, dir, user, parseSID(t, runner))
}

// Give the CLI read and write access to this one substitute pipe. The CLI
// must reach the ownership check, so an ACL refusal cannot pass this test.
func observeRecoveryPipe(t *testing.T, dir string, user, runner *windows.SID) {
	name, err := windows.UTF16PtrFromString(waitForPipePeer(t, dir, "server"))
	if err != nil {
		t.Fatal(err)
	}
	sd := parseSD(t, fmt.Sprintf("O:%[1]sD:P(A;;FA;;;%[1]s)(A;;GRGW;;;%[2]s)", user, runner))
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	h, err := windows.CreateNamedPipe(name, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_FIRST_PIPE_INSTANCE|windows.FILE_FLAG_OVERLAPPED,
		windows.PIPE_REJECT_REMOTE_CLIENTS, 1, pipeBuffer, pipeBuffer, 0, sa)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	if err := checkPipeOwner(h, user); err != nil {
		t.Fatal(err)
	}
	// Arm the connection before signalling readiness. The CLI can close
	// immediately, before a subsequent ConnectNamedPipe could observe it.
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(event)
	ov := &windows.Overlapped{HEvent: event}
	var pin runtime.Pinner
	pin.Pin(ov)
	defer pin.Unpin()
	if err := windows.ConnectNamedPipe(h, ov); !errors.Is(err, windows.ERROR_IO_PENDING) {
		t.Fatalf("expected a pending connection, got %v", err)
	}
	signalPipePeer(t, dir, "ready", "listening")
	var transferred uint32
	if err := windows.GetOverlappedResult(h, ov, &transferred, true); err != nil {
		t.Fatal(err)
	}
	var n uint32
	read := &windows.Overlapped{HEvent: event}
	pin.Pin(read)
	buf := make([]byte, pipeBuffer)
	pin.Pin(&buf[0])
	err = windows.ReadFile(h, buf, &n, read)
	if errors.Is(err, windows.ERROR_IO_PENDING) {
		err = windows.GetOverlappedResult(h, read, &n, true)
	}
	if n != 0 || !errors.Is(err, windows.ERROR_BROKEN_PIPE) {
		t.Fatalf("substitute server read %d bytes, error %v", n, err)
	}
	signalPipePeer(t, dir, "empty", "0")
}
