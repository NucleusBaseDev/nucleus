//go:build !windows

// These tests exercise the Unix control socket (control.go) and start a real
// serve with SIGTERM under /tmp; control_windows_test.go covers Windows.

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"uuid"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

type failingAuditor struct{}

func (failingAuditor) Record(context.Context, pipeline.Tx, *pipeline.Call, string) error {
	return errors.New("audit failure")
}

func controlEnv(t *testing.T) (string, *sqlite.Manager, *pipeline.Dispatcher, *httpadapter.SignInLimiter, func(string, string, string) int) {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "nuc-control-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	m, err := sqlite.Open(context.Background(), dir, sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	log := slog.New(slog.DiscardHandler)
	d := pipeline.New(m, pipeline.Hooks{Auditor: sqlite.AuditHook{}}, log)
	store := sqlite.NewOrgStore(m)
	_, err = org.PrepareRoot(context.Background(), d, store, "test password long enough", log)
	if err != nil {
		t.Fatal(err)
	}
	limit := httpadapter.NewSignInLimiter()
	h := httpadapter.New(httpadapter.Config{Dispatcher: d, Org: org.NewReader(store), SignInLimiter: limit})
	call := func(name, username, ip string) int {
		b, _ := json.Marshal(map[string]any{"commandId": uuid.NewV7().String(), "payload": map[string]string{"username": username, "password": "wrong"}})
		req := httptest.NewRequest("POST", "/api/v1/cmd/"+name, bytes.NewReader(b))
		req.RemoteAddr = ip + ":1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	return dir, m, d, limit, call
}
func lockUser(t *testing.T, call func(string, string, string) int) {
	t.Helper()
	for i := 0; i < 5; i++ {
		if n := call(org.CmdSignIn, "root", fmt.Sprintf("192.0.2.%d", i+1)); n != 401 {
			t.Fatalf("failed sign-in: %d", n)
		}
	}
	if n := call(org.CmdSignIn, "root", "192.0.2.20"); n != 429 {
		t.Fatalf("expected username lock: %d", n)
	}
}
func TestLocalUnlockCLIAndAudit(t *testing.T) {
	dir, m, d, limit, call := controlEnv(t)
	lockUser(t, call)
	c, err := startControl(dir, d, limit, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var out, stderr bytes.Buffer
	if code := run([]string{"unlock-signin", "--data", dir, "  ROOT  "}, &out, &stderr); code != 0 {
		t.Fatalf("unlock: %d %s", code, stderr.String())
	}
	if n := call(org.CmdSignIn, "root", "192.0.2.21"); n != 401 {
		t.Fatalf("username remained locked: %d", n)
	}
	if n := call(org.CmdRecordLocalUnlock, "root", "192.0.2.21"); n != 404 {
		t.Fatalf("public command accessible: %d", n)
	}
	var count int
	err = m.Read(context.Background(), pipeline.InstanceFile(), func(q sqlite.Querier) error {
		return q.QueryRowContext(context.Background(), `SELECT count(*) FROM audit_log WHERE kind = ? AND json_extract(details, '$.username') = 'root' AND json_extract(details, '$.source') = 'local'`, org.AuditLocalUnlock).Scan(&count)
	})
	if err != nil || count != 1 {
		t.Fatalf("audit: %d %v", count, err)
	}
	out.Reset()
	stderr.Reset()
	if code := run([]string{"unlock-signin", "--data", dir, "not-an-account"}, &out, &stderr); code == 0 {
		t.Fatal("unknown account succeeded")
	}
}
func TestLocalUnlockAuditFailureRetainsLock(t *testing.T) {
	dir, m, _, limit, call := controlEnv(t)
	lockUser(t, call)
	d := pipeline.New(m, pipeline.Hooks{Auditor: failingAuditor{}}, slog.New(slog.DiscardHandler))
	c, err := startControl(dir, d, limit, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var out bytes.Buffer
	if code := run([]string{"unlock-signin", "--data", dir, "root"}, &out, &out); code == 0 {
		t.Fatal("audit failure succeeded")
	}
	if n := call(org.CmdSignIn, "root", "192.0.2.21"); n != 429 {
		t.Fatalf("audit failure cleared lock: %d", n)
	}
}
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

func TestControlConcurrentClientsAndListenerFailure(t *testing.T) {
	dir, _, d, limit, _ := controlEnv(t)
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	c, err := startControl(dir, d, limit, log)
	if err != nil {
		t.Fatal(err)
	}
	// A stalled client must not hold up a subsequent complete request.
	path := c.ln.Addr().String()
	stalled, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()
	var out bytes.Buffer
	if code := run([]string{"unlock-signin", "--data", dir, "root"}, &out, &out); code != 0 {
		t.Fatalf("second request: %s", out.String())
	}
	_ = stalled.Close()
	// An unexpected listener close is surfaced; an ordinary Close is quiet.
	_ = c.ln.Close()
	<-c.done
	if !strings.Contains(logs.String(), "local sign-in recovery unavailable") {
		t.Fatalf("missing listener warning: %s", logs.String())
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

// A subprocess exercises serve, its live HTTP handler, CLI, and shutdown.
func TestServeControlHelper(t *testing.T) {
	if os.Getenv("NUCLEUS_TEST_SERVE") != "1" {
		return
	}
	var hook func(http.Handler)
	if os.Getenv("NUCLEUS_TEST_LOCK_USER") == "1" {
		hook = func(h http.Handler) {
			for i := 1; i <= 5; i++ {
				b, _ := json.Marshal(map[string]any{"commandId": uuid.NewV7().String(), "payload": map[string]string{"username": "root", "password": "wrong"}})
				req := httptest.NewRequest("POST", "/api/v1/cmd/"+org.CmdSignIn, bytes.NewReader(b))
				req.RemoteAddr = fmt.Sprintf("192.0.2.%d:1234", i)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != 401 {
					panic(fmt.Sprintf("failed to prepare lock: %d", rec.Code))
				}
			}
		}
	}
	if err := serveWithHandlerHook([]string{"--data", os.Getenv("NUCLEUS_TEST_DATA"), "--listen", "127.0.0.1:0"}, os.Stdout, os.Stderr, hook); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func startRealServe(t *testing.T, dir string, lock bool) (string, string) {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestServeControlHelper$")
	cmd.Env = append(os.Environ(), fmt.Sprintf("NUCLEUS_TEST_LOCK_USER=%d", map[bool]int{false: 0, true: 1}[lock]), "NUCLEUS_TEST_SERVE=1", "NUCLEUS_TEST_DATA="+dir, "NUCLEUS_ROOT_PASSWORD=test password long enough", "NUCLEUS_DOMAIN=")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	logs := make(chan string, 100)
	go func() {
		sc := bufio.NewScanner(pipe)
		for sc.Scan() {
			logs <- sc.Text()
		}
		close(logs)
	}()
	t.Cleanup(func() { _ = cmd.Process.Signal(syscall.SIGTERM); _ = cmd.Wait() })
	var startup strings.Builder
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	for {
		select {
		case line, ok := <-logs:
			if !ok {
				t.Fatal("server exited before serving")
			}
			startup.WriteString(line + "\n")
			var rec struct {
				Message string `json:"msg"`
				Addr    string `json:"addr"`
			}
			if json.Unmarshal([]byte(line), &rec) == nil && rec.Message == "serving" {
				return rec.Addr, startup.String()
			}
		case <-timer.C:
			t.Fatal("server startup timed out")
		}
	}
}

func TestServeWiresUnlockToHTTP(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "nuc-serve-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	addr, _ := startRealServe(t, dir, true)
	call := func() int {
		client := &http.Client{Timeout: 5 * time.Second}
		b, _ := json.Marshal(map[string]any{"commandId": uuid.NewV7().String(), "payload": map[string]string{"username": "root", "password": "wrong"}})
		res, err := client.Post("http://"+addr+"/api/v1/cmd/"+org.CmdSignIn, "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		return res.StatusCode
	}
	if n := call(); n != 429 {
		t.Fatalf("username not locked: %d", n)
	}

	var out bytes.Buffer
	if code := run([]string{"unlock-signin", "--data", dir, "root"}, &out, &out); code != 0 {
		t.Fatalf("unlock: %s", out.String())
	}
	if n := call(); n != 401 {
		t.Fatalf("HTTP limiter not cleared: %d", n)
	}
}

func TestServeUnsafeControlStillServes(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("data-owned control path applies to non-root services")
	}
	dir, err := os.MkdirTemp("/tmp", "nuc-serve-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := os.Mkdir(filepath.Join(dir, controlDir), 0755); err != nil {
		t.Fatal(err)
	}
	// Warning precedes the serving line; capture both through a separate helper.
	addr, startup := startRealServe(t, dir, false)
	if !strings.Contains(startup, "local sign-in recovery unavailable") {
		t.Fatalf("missing warning: %s", startup)
	}
	res, err := http.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("health: %d", res.StatusCode)
	}
	var out bytes.Buffer
	if code := run([]string{"unlock-signin", "--data", dir, "root"}, &out, &out); code == 0 {
		t.Fatal("unsafe control available")
	}
}

func TestControlSaturationRefusesInsteadOfQueueing(t *testing.T) {
	dir, _, d, limit, _ := controlEnv(t)
	admitted := make(chan struct{}, controlMaxClients)
	c, err := startControlWithHook(dir, d, limit, slog.New(slog.DiscardHandler), func() { admitted <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var clients []net.Conn
	for range controlMaxClients {
		conn, err := net.Dial("unix", c.ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		clients = append(clients, conn)
		_, _ = conn.Write([]byte("{"))
		select {
		case <-admitted:
		case <-time.After(time.Second):
			t.Fatal("worker did not start")
		}
	}
	defer func() {
		for _, conn := range clients {
			_ = conn.Close()
		}
	}()
	// All worker slots are held by incomplete requests.
	var out bytes.Buffer
	started := time.Now()
	if code := run([]string{"unlock-signin", "--data", dir, "root"}, &out, &out); code == 0 || (!strings.Contains(out.String(), "busy") && !strings.Contains(out.String(), "outcome unknown")) {
		t.Fatalf("saturated request: %d %s", code, out.String())
	}
	if time.Since(started) > time.Second {
		t.Fatal("busy response was delayed")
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

type deadlineAuditor struct{ deadline chan time.Time }

func (a deadlineAuditor) Record(ctx context.Context, _ pipeline.Tx, _ *pipeline.Call, _ string) error {
	deadline, _ := ctx.Deadline()
	a.deadline <- deadline
	<-ctx.Done()
	return ctx.Err()
}

func TestControlReadAndDispatchShareDeadline(t *testing.T) {
	_, m, _, limit, call := controlEnv(t)
	lockUser(t, call)
	auditDeadline := make(chan time.Time, 1)
	d := pipeline.New(m, pipeline.Hooks{Auditor: deadlineAuditor{auditDeadline}}, slog.New(slog.DiscardHandler))
	server, client := net.Pipe()
	defer client.Close()
	deadline := time.Now().Add(500 * time.Millisecond)
	done := make(chan struct{})
	go func() { defer close(done); handleControl(server, d, limit, deadline) }()
	// Consume part of the request budget before the request is complete.
	<-time.After(250 * time.Millisecond)
	req, _ := json.Marshal(controlRequest{Username: "root", RequestID: uuid.NewV7().String(), Deadline: deadline.UnixNano()})
	if _, err := client.Write(append(req, '\n')); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-auditDeadline:
		if !got.Equal(deadline) {
			t.Fatalf("dispatch deadline %s, want %s", got, deadline)
		}
	case <-time.After(time.Second):
		t.Fatal("audit not reached")
	}
	_ = client.SetReadDeadline(time.Now().Add(time.Second))
	_, _ = bufio.NewReader(client).ReadString('\n')
	<-done
	if n := call(org.CmdSignIn, "root", "192.0.2.21"); n != 429 {
		t.Fatalf("expired request cleared lock: %d", n)
	}
}

func TestControlAuditIDsDistinguishRepeatedRequests(t *testing.T) {
	dir, m, d, limit, _ := controlEnv(t)
	c, err := startControl(dir, d, limit, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ids := make(chan string, 2)
	errs := make(chan string, 2)
	for range 2 {
		go func() {
			var out bytes.Buffer
			if code := run([]string{"unlock-signin", "--data", dir, "root"}, &out, &out); code != 0 {
				errs <- out.String()
				return
			}
			fields := strings.Fields(out.String())
			ids <- fields[len(fields)-1]
		}()
	}
	got := make([]string, 0, 2)
	for range 2 {
		select {
		case id := <-ids:
			got = append(got, id)
		case err := <-errs:
			t.Fatal(err)
		}
	}
	if got[0] == got[1] {
		t.Fatal("request IDs repeated")
	}
	for _, id := range got {
		var n int
		err := m.Read(context.Background(), pipeline.InstanceFile(), func(q sqlite.Querier) error {
			return q.QueryRowContext(context.Background(), `SELECT count(*) FROM audit_log WHERE kind = ? AND command_id = ? AND json_extract(details, '$.username') = 'root'`, org.AuditLocalUnlock, id).Scan(&n)
		})
		if err != nil || n != 1 {
			t.Fatalf("audit ID %s: count %d error %v", id, n, err)
		}
	}
}

func TestControlDoesNotDispatchExpiredClientRequest(t *testing.T) {
	_, m, _, limit, call := controlEnv(t)
	lockUser(t, call)
	auditDeadline := make(chan time.Time, 1)
	d := pipeline.New(m, pipeline.Hooks{Auditor: deadlineAuditor{auditDeadline}}, slog.New(slog.DiscardHandler))
	server, client := net.Pipe()
	done := make(chan struct{})
	go func() { defer close(done); handleControl(server, d, limit, time.Now().Add(time.Second)) }()
	req, _ := json.Marshal(controlRequest{Username: "root", RequestID: uuid.NewV7().String(), Deadline: time.Now().Add(-time.Second).UnixNano()})
	if _, err := client.Write(append(req, '\n')); err != nil {
		t.Fatal(err)
	}
	<-done
	_ = client.Close()
	select {
	case <-auditDeadline:
		t.Fatal("expired request reached audit")
	default:
	}
	if n := call(org.CmdSignIn, "root", "192.0.2.21"); n != 429 {
		t.Fatalf("expired request cleared lock: %d", n)
	}
}

func TestLostResponseRequestIDMatchesCommittedAudit(t *testing.T) {
	_, m, d, limit, call := controlEnv(t)
	lockUser(t, call)
	server, client := net.Pipe()
	deadline := time.Now().Add(5 * time.Second)
	done := make(chan struct{})
	go func() { defer close(done); handleControl(server, d, limit, deadline) }()
	id := uuid.NewV7().String()
	req, _ := json.Marshal(controlRequest{Username: "root", RequestID: id, Deadline: deadline.UnixNano()})
	if _, err := client.Write(append(req, '\n')); err != nil {
		t.Fatal(err)
	}
	_ = client.Close()
	<-done
	var n int
	err := m.Read(context.Background(), pipeline.InstanceFile(), func(q sqlite.Querier) error {
		return q.QueryRowContext(context.Background(), `SELECT count(*) FROM audit_log WHERE kind = ? AND command_id = ?`, org.AuditLocalUnlock, id).Scan(&n)
	})
	if err != nil || n != 1 {
		t.Fatalf("audit ID %s count %d error %v", id, n, err)
	}
	if status := call(org.CmdSignIn, "root", "192.0.2.21"); status != 401 {
		t.Fatalf("request did not unlock: %d", status)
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

// TestServeWiresTrustedProxies: NUCLEUS_TRUSTED_PROXIES reaches the live
// handler. A request from the trusted loopback peer that says it came over
// https gets HSTS; the startup log names the networks.
func TestServeWiresTrustedProxies(t *testing.T) {
	dir, err := os.MkdirTemp("/tmp", "nuc-serve-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("NUCLEUS_TRUSTED_PROXIES", "127.0.0.1/32")
	addr, startup := startRealServe(t, dir, false)
	if !strings.Contains(startup, `"trusted_proxies":"127.0.0.1/32"`) {
		t.Fatalf("startup log does not name the trusted proxies: %s", startup)
	}
	req, err := http.NewRequest("GET", "http://"+addr+"/api/v1/session", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Forwarded-Proto", "https")
	res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.Header.Get("Strict-Transport-Security") == "" {
		t.Fatal("no HSTS through a trusted https proxy")
	}

	// /mcp through the proxy: the proxy sends the backend's own Host and the
	// public host in X-Forwarded-Host, so neither the Origin check nor the
	// SDK's localhost DNS-rebinding protection refuses it.
	jar := map[string]*http.Cookie{}
	post := func(path string, body any, hdr map[string]string) *http.Response {
		t.Helper()
		var rd *bytes.Reader
		if s, ok := body.(string); ok {
			rd = bytes.NewReader([]byte(s))
		} else {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req, err := http.NewRequest("POST", "http://"+addr+path, rd)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		for _, c := range jar {
			req.AddCookie(c)
		}
		res, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range res.Cookies() {
			jar[c.Name] = c
		}
		return res
	}
	res = post("/api/v1/cmd/"+org.CmdSignIn, map[string]any{"commandId": uuid.NewV7().String(),
		"payload": map[string]string{"username": "root", "password": "test password long enough"}}, nil)
	var signIn struct {
		Session struct {
			CSRFToken string `json:"csrfToken"`
		} `json:"session"`
	}
	if err := json.NewDecoder(res.Body).Decode(&signIn); err != nil || res.StatusCode != 200 {
		t.Fatalf("sign in = %d %v", res.StatusCode, err)
	}
	res.Body.Close()
	res = post("/api/v1/cmd/"+org.CmdCreateAccessToken, map[string]any{"commandId": uuid.NewV7().String(),
		"payload": map[string]string{"tokenId": uuid.NewV7().String(), "name": "proxy"}}, map[string]string{"X-CSRF-Token": signIn.Session.CSRFToken})
	var created struct {
		Result struct {
			Token string `json:"token"`
		} `json:"result"`
	}
	if err := json.NewDecoder(res.Body).Decode(&created); err != nil || res.StatusCode != 200 || created.Result.Token == "" {
		t.Fatalf("create token = %d %v", res.StatusCode, err)
	}
	res.Body.Close()
	jar = map[string]*http.Cookie{}
	res = post("/mcp", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"org_list","arguments":{}}}`, map[string]string{
		"Authorization":        "Bearer " + created.Result.Token,
		"Accept":               "application/json, text/event-stream",
		"Mcp-Protocol-Version": "2025-11-25",
		"Origin":               "https://nucleus.example.com",
		"X-Forwarded-Proto":    "https",
		"X-Forwarded-Host":     "nucleus.example.com",
	})
	res.Body.Close()
	if res.StatusCode == 403 {
		t.Fatal("/mcp through a trusted proxy was refused")
	}
}
