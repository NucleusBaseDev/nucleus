//go:build windows

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private/privatetest"
)

// The machine's temporary folder may admit other accounts, which would make
// recovery unavailable in every test, so the check of parent folders ends
// there. TestDataPathChecksParents covers it.
func TestMain(m *testing.M) {
	tmp, err := private.RealPath(os.TempDir())
	if err != nil {
		panic(err)
	}
	controlTrustedAbove = tmp
	os.Exit(m.Run())
}

func controlTempDir(t *testing.T, prefix string) string {
	t.Helper()
	dir, err := private.MkdirTemp("", prefix)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func dialTestControl(ln net.Listener) (net.Conn, error) {
	return dialPipe(ln.Addr().String(), time.Now().Add(time.Second))
}

// makeControlDirUnsafe gives data a control folder that others can use.
func makeControlDirUnsafe(t *testing.T, data string) {
	t.Helper()
	dir := filepath.Join(data, controlDir)
	if err := private.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	allow(t, dir, "(A;OICI;0x1200a9;;;WD)") // read and execute, as 0755
}

// allow adds one entry to a folder's access list.
func allow(t *testing.T, dir, ace string) {
	t.Helper()
	user, err := private.CurrentUser()
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := parseSD(t, fmt.Sprintf("D:P(A;OICI;FA;;;%s)%s", user, ace)).DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil); err != nil {
		t.Fatal(err)
	}
}

func parseSD(t *testing.T, sddl string) *windows.SECURITY_DESCRIPTOR {
	t.Helper()
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		t.Fatalf("%s: %v", sddl, err)
	}
	return sd
}

func parseSID(t *testing.T, s string) *windows.SID {
	t.Helper()
	sid, err := windows.StringToSid(s)
	if err != nil {
		t.Fatal(err)
	}
	return sid
}

// serveAlone gives the server its own process group, which Ctrl+Break can
// reach without stopping the test.
func serveAlone(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
}

func stopServe(cmd *exec.Cmd) error {
	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(cmd.Process.Pid))
}

func TestControlPipeAdmitsOnlyTheServersAccount(t *testing.T) {
	dir, _, d, limit, _ := controlEnv(t)
	c, err := startControl(dir, d, limit, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	privatetest.CheckTree(t, filepath.Join(dir, controlDir))
	conn, err := dialPipe(c.ln.Addr().String(), time.Now().Add(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	user, err := private.CurrentUser()
	if err != nil {
		t.Fatal(err)
	}
	err = conn.handle(func(h windows.Handle) error {
		if err := checkPipeOwner(h, user); err != nil {
			t.Errorf("our own pipe: %v", err)
		}
		if err := checkPipeOwner(h, parseSID(t, otherAccount)); err == nil {
			t.Error("a pipe of another account was trusted")
		}
		sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			return err
		}
		if other, err := untrustedAccess(sd, user, anyAccess); other != nil || err != nil {
			t.Errorf("the pipe admits %v %v", other, err)
		}
		if dacl, _, err := sd.DACL(); err != nil || dacl.AceCount != 1 {
			t.Errorf("the pipe's access list: %v %v", dacl, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// The name can't be taken a second time, by us or anyone else.
	if _, err := listenPipe(c.ln.Addr().String(), user); err == nil {
		t.Fatal("a second server took the pipe's name")
	}
}

// A client that hides who it is gets no answer.
func TestControlRefusesAnAnonymousClient(t *testing.T) {
	dir, _, d, limit, _ := controlEnv(t)
	c, err := startControl(dir, d, limit, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	name, err := windows.UTF16PtrFromString(c.ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	const anonymous = 0 // SECURITY_ANONYMOUS
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|anonymous, 0)
	if err != nil {
		t.Fatal(err)
	}
	conn := pipeConn{os.NewFile(uintptr(h), "client")}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(controlTimeout)); err != nil {
		t.Fatal(err)
	}
	_, _ = conn.Write([]byte("{}\n")) // may fail: the server hangs up
	if b, err := io.ReadAll(conn); len(b) != 0 || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("the server answered %q %v", b, err)
	}
}

func TestControlPipeLifecycle(t *testing.T) {
	dir, _, d, limit, _ := controlEnv(t)
	refused := func(when, want string) {
		t.Helper()
		var out bytes.Buffer
		if code := run([]string{"unlock-signin", "--data", dir, "root"}, &out, &out); code == 0 || !strings.Contains(out.String(), want) {
			t.Fatalf("%s: code %d %s", when, code, out.String())
		}
	}
	refused("never started", "no running server uses the data folder")
	log := slog.New(slog.DiscardHandler)
	c, err := startControl(dir, d, limit, log)
	if err != nil {
		t.Fatal(err)
	}
	first := c.ln.Addr().String()
	conn, err := dialTestControl(c.ln)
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
	file := filepath.Join(dir, controlDir, controlPipeFile)
	if b, err := os.ReadFile(file); err != nil || string(b) != first {
		t.Fatalf("pipe file: %q %v", b, err)
	}
	c.Close()
	if _, err := os.Lstat(file); !os.IsNotExist(err) {
		t.Fatalf("pipe file not removed: %v", err)
	}
	refused("stopped", "no running server uses the data folder")

	// As a killed server leaves it: a name nothing listens on.
	if err := os.WriteFile(file, []byte(first), 0o600); err != nil {
		t.Fatal(err)
	}
	refused("killed", "no running server uses the data folder")
	if c, err = startControl(dir, d, limit, log); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.ln.Addr().String() == first {
		t.Fatal("the pipe's name can be predicted")
	}
	// A copied control folder does not lead to the original's server.
	if err := os.WriteFile(file, []byte(pipePrefix(`C:\other`)+"x"), 0o600); err != nil {
		t.Fatal(err)
	}
	refused("another folder's pipe", "does not name this data folder's server")
}

// A lost or invalid answer is reported as unknown, with the request ID the
// server received.
func TestUnlockLostResponseIsIndeterminate(t *testing.T) {
	for _, reply := range []string{"", "{}\n", "invalid\n"} {
		t.Run(fmt.Sprintf("reply-%q", reply), func(t *testing.T) {
			dir, _, _, _, _ := controlEnv(t)
			ln, err := listenControl(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			received := make(chan controlRequest, 1)
			go func() {
				defer close(received)
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				var req controlRequest
				_ = json.NewDecoder(bufio.NewReader(conn)).Decode(&req) // checked below
				_, _ = conn.Write([]byte(reply))
				received <- req
			}()
			var out bytes.Buffer
			code := run([]string{"unlock-signin", "--data", dir, "root"}, &out, &out)
			req := <-received
			if code == 0 || !strings.Contains(out.String(), "outcome unknown") || req.RequestID == "" || !strings.Contains(out.String(), req.RequestID) {
				t.Fatalf("code %d request %+v output %s", code, req, out.String())
			}
		})
	}
}

// Ctrl+Break stops the server as Ctrl+C does: cleanly, and with its last
// writes in the database.
func TestServeStopsCleanly(t *testing.T) {
	dir := controlTempDir(t, "nuc-serve-")
	cmd := exec.Command(os.Args[0], "-test.run=^TestServeControlHelper$")
	cmd.Env = append(os.Environ(), "NUCLEUS_TEST_LOCK_USER=0", "NUCLEUS_TEST_SERVE=1", "NUCLEUS_TEST_DATA="+dir,
		"NUCLEUS_ROOT_PASSWORD=test password long enough", "NUCLEUS_DOMAIN=")
	serveAlone(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })
	var logs strings.Builder
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		logs.WriteString(sc.Text() + "\n")
		if !strings.Contains(sc.Text(), `"msg":"serving"`) {
			continue
		}
		var out bytes.Buffer
		if code := run([]string{"restore", "--data", dir, t.TempDir()}, &out, &out); code != 1 || !strings.Contains(out.String(), fmt.Sprintf("pid %d", cmd.Process.Pid)) {
			t.Fatalf("restore while serving: %d %s", code, out.String())
		}
		if err := stopServe(cmd); err != nil {
			t.Fatal(err)
		}
	}
	if err := cmd.Wait(); err != nil || !strings.Contains(logs.String(), "shutting down") {
		t.Fatalf("exit: %v\n%s", err, logs.String())
	}
	// A clean close folds the write-ahead log into the database.
	if _, err := os.Stat(filepath.Join(dir, "instance.db-wal")); !os.IsNotExist(err) {
		t.Fatalf("instance.db-wal is left: %v", err)
	}
	if held, _ := lockHeld(dir); held {
		t.Fatal("the lock is still held")
	}
}
