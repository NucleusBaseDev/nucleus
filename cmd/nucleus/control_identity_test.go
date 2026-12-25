//go:build linux || darwin

package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// Only the disposable CI jobs opt in. Both processes run unprivileged.
// The socket is the only content of the fixture. The normal filesystem
// checks would otherwise prevent us from reaching the peer checks.
func TestRecoveryAcrossUsers(t *testing.T) {
	if os.Getenv("NUCLEUS_TEST_PEER_UID") != "1" {
		t.Skip("requires the two-UID CI fixture")
	}
	if os.Geteuid() <= 1 {
		t.Fatal("run as the ordinary runner account")
	}
	t.Run("client", rejectOtherClient)
	t.Run("server", rejectOtherServer)
}

func peerCommand(t *testing.T, role, path string) *exec.Cmd {
	t.Helper()
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, "sudo", "-n", "-u", "daemon", "--", bin,
		"-test.run=^TestRecoveryPeerProcess$", "--", role, path)
	cmd.Dir = "/tmp"
	cmd.Stderr = os.Stderr
	return cmd
}

func rejectOtherClient(t *testing.T) {
	dir := controlTempDir(t, "peer-")
	var admitted atomic.Bool
	server, err := startControlWithHook(dir, nil, nil, slog.New(slog.DiscardHandler), func() { admitted.Store(true) })
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	path := filepath.Join(dir, controlDir, controlSocket)
	for _, folder := range []string{dir, filepath.Dir(path)} {
		if err := os.Chmod(folder, 0711); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(path, 0622); err != nil {
		t.Fatal(err)
	}
	out, err := peerCommand(t, "client", path).Output()
	if err != nil || !bytes.Contains(out, []byte("client refused")) || admitted.Load() {
		t.Fatalf("different client: %v, admitted=%t, output=%s", err, admitted.Load(), out)
	}
	t.Logf("service UID %d refused connected UID 1 before admission", os.Geteuid())
}

func rejectOtherServer(t *testing.T) {
	dir := controlTempDir(t, "peer-")
	path, err := newControlPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Let the helper bind in a separate empty directory. Present that
	// socket with the expected file owner but a different listening UID.
	stage := controlTempDir(t, "bind-")
	if err := os.Chmod(stage, 0733); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(stage, controlSocket)
	cmd := peerCommand(t, "server", src)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(stdout)
	line, err := reader.ReadString('\n')
	if err != nil || line != "ready\n" {
		_ = cmd.Wait() // report the helper's output below
		t.Fatalf("listen: %q, %v", line, err)
	}
	err = tryOtherServer(dir, src, path)
	output, readErr := io.ReadAll(reader)
	waitErr := cmd.Wait()
	if err != nil || readErr != nil || waitErr != nil || !bytes.Contains(output, []byte("zero bytes")) {
		t.Fatalf("CLI: %v, read: %v, helper: %v, output: %s", err, readErr, waitErr, output)
	}
	t.Logf("CLI UID %d rejected UID 1 with zero bytes sent", os.Geteuid())
}

func tryOtherServer(dir, src, path string) error {
	if err := os.Rename(src, path); err != nil {
		return err
	}
	// The destination is private to the runner. Only change the test socket.
	if out, err := exec.Command("sudo", "-n", "chown", "-h", strconv.Itoa(os.Geteuid()), path).CombinedOutput(); err != nil {
		return fmt.Errorf("set fixture owner: %s: %w", out, err)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("missing fixture socket at %s", path)
	}
	if err := os.Chmod(path, 0600); err != nil {
		return err
	}
	err := unlockSignIn([]string{"--data", dir, "synthetic-test-user"}, io.Discard, io.Discard)
	if err == nil {
		return errors.New("CLI accepted a different server UID")
	}
	if !strings.Contains(err.Error(), "untrusted control server") {
		return fmt.Errorf("expected peer refusal, got %w", err)
	}
	return nil
}

// TestRecoveryPeerProcess runs as the second account. A failed connection,
// a timeout or a path permission error cannot count as a peer refusal.
func TestRecoveryPeerProcess(t *testing.T) {
	if len(os.Args) < 4 || os.Args[len(os.Args)-3] != "--" {
		t.Skip("subprocess only")
	}
	if os.Geteuid() != 1 {
		t.Fatal("wrong peer identity")
	}
	role, path := os.Args[len(os.Args)-2], os.Args[len(os.Args)-1]
	if role == "client" {
		conn, err := net.DialTimeout("unix", path, controlTimeout)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		expectPeerClose(t, conn)
		fmt.Fprintln(os.Stdout, "client refused")
		return
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ln.SetUnlinkOnClose(false)
	if err := ln.SetDeadline(time.Now().Add(2 * controlTimeout)); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintln(os.Stdout, "ready")
	conn, err := ln.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	expectPeerClose(t, conn)
	fmt.Fprintln(os.Stdout, "zero bytes")
}

func expectPeerClose(t *testing.T, conn net.Conn) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(controlTimeout)); err != nil {
		t.Fatal(err)
	}
	if n, err := conn.Read(make([]byte, 1)); n != 0 || !(errors.Is(err, io.EOF) || errors.Is(err, syscall.ECONNRESET)) {
		t.Fatalf("expected refusal before any bytes, got %d bytes and %v", n, err)
	}
}
