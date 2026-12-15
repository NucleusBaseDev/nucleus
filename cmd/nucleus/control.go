//go:build !windows

// The local control socket (unlock-signin) trusts Unix file ownership and
// peer credentials; control_windows.go reports it unsupported on Windows.

package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"uuid"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

const controlMax = 4096
const controlTimeout = 5 * time.Second
const controlDir = ".control"
const controlSocket = "unlock.sock"
const controlMaxClients = 8

// Root cannot trust a directory controlled by the data owner to identify the
// running service. Root-run services put their socket in a root-only directory.
var rootControlBase = "/var/run/nucleus-control"

type controlRequest struct {
	Username  string `json:"username"`
	RequestID string `json:"requestId"`
	Deadline  int64  `json:"deadline"`
}
type controlResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// safeControlPath checks that no untrusted user can replace the socket or
// any directory leading to it. Sticky directories protect entries by owner.
func safeDataPath(data string) (string, uint32, error) {
	abs, err := filepath.Abs(data)
	if err != nil {
		return "", 0, err
	}
	// Resolve system aliases such as /var -> /private/var, then inspect the
	// actual directory chain and the private directory without following links.
	abs, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return "", 0, err
	}
	var owner uint32
	for p := abs; ; p = filepath.Dir(p) {
		st, err := os.Lstat(p)
		if err != nil {
			return "", 0, err
		}
		sys, ok := st.Sys().(*syscall.Stat_t)
		if !ok || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return "", 0, fmt.Errorf("unsafe control path: %s", p)
		}
		if p == abs {
			owner = sys.Uid
			if os.Geteuid() != 0 && owner != uint32(os.Geteuid()) {
				return "", 0, errors.New("control data directory is not owned by the service account")
			}
		}
		if sys.Uid != 0 && sys.Uid != owner {
			return "", 0, fmt.Errorf("unsafe control path owner: %s", p)
		}
		if st.Mode().Perm()&0o022 != 0 && (p == abs || st.Mode()&os.ModeSticky == 0) {
			return "", 0, fmt.Errorf("unsafe writable control path: %s", p)
		}
		next := filepath.Dir(p)
		if next == p {
			break
		}
	}
	return abs, owner, nil
}

func safeControlPath(data string, requireSocket bool) (string, error) {
	abs, owner, err := safeDataPath(data)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(abs, controlDir)
	st, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || sys.Uid != owner || st.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("unsafe control directory: %s", dir)
	}
	path := filepath.Join(dir, controlSocket)
	st, err = os.Lstat(path)
	if os.IsNotExist(err) && !requireSocket {
		return path, nil
	}
	if err != nil {
		return "", err
	}
	sys, ok = st.Sys().(*syscall.Stat_t)
	if !ok || st.Mode()&os.ModeSocket == 0 || sys.Uid != owner || st.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("unsafe control socket: %s", path)
	}
	return path, nil
}

// rootControlPath never trusts a data-owner-controlled socket. The resolved
// data path identifies the instance, while the socket's parent is root-only.
func rootControlPath(data string, create bool) (string, error) {
	abs, _, err := safeDataPath(data)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(rootControlBase))
	if err != nil {
		return "", err
	}
	parent, owner, err := safeDataPath(parent)
	if err != nil || owner != 0 {
		return "", errors.New("unsafe root control parent")
	}
	dir := filepath.Join(parent, filepath.Base(rootControlBase))
	if create {
		if err := os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
			return "", err
		}
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || sys.Uid != 0 || st.Mode().Perm()&0077 != 0 {
		return "", errors.New("unsafe root control directory")
	}
	sum := sha256.Sum256([]byte(abs))
	path := filepath.Join(dir, fmt.Sprintf("%x.sock", sum[:12]))
	st, err = os.Lstat(path)
	if os.IsNotExist(err) && create {
		return path, nil
	}
	if err != nil {
		return "", err
	}
	sys, ok = st.Sys().(*syscall.Stat_t)
	if !ok || st.Mode()&os.ModeSocket == 0 || sys.Uid != 0 || st.Mode().Perm()&0077 != 0 {
		return "", errors.New("unsafe root control socket")
	}
	return path, nil
}

func authorizedControlPeer(uid, owner uint32) bool { return uid == 0 || uid == owner }

type localControl struct {
	ln      *net.UnixListener
	done    chan struct{}
	closing atomic.Bool
}

func startControl(data string, d *pipeline.Dispatcher, limit *httpadapter.SignInLimiter, log *slog.Logger) (*localControl, error) {
	return startControlWithHook(data, d, limit, log, nil)
}

func startControlWithHook(data string, d *pipeline.Dispatcher, limit *httpadapter.SignInLimiter, log *slog.Logger, admitted func()) (*localControl, error) {
	var path string
	var err error
	if os.Geteuid() == 0 {
		path, err = rootControlPath(data, true)
	} else {
		var abs string
		abs, _, err = safeDataPath(data)
		if err == nil {
			dir := filepath.Join(abs, controlDir)
			if e := os.Mkdir(dir, 0700); e != nil && !os.IsExist(e) {
				err = e
			}
			if err == nil {
				path, err = safeControlPath(data, false)
			}
		}
	}
	if err != nil {
		return nil, err
	}
	// The exclusive data lock proves a safe existing socket is stale.
	if _, err := os.Lstat(path); err == nil {
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = ln.Close()
		return nil, err
	}
	c := &localControl{ln: ln, done: make(chan struct{})}
	go func() {
		var workers sync.WaitGroup
		slots := make(chan struct{}, controlMaxClients)
		defer func() { workers.Wait(); close(c.done) }()
		for {
			conn, err := ln.AcceptUnix()
			if err != nil {
				if !c.closing.Load() {
					log.Warn("local sign-in recovery unavailable", slog.String("error", err.Error()))
				}
				return
			}
			deadline := time.Now().Add(controlTimeout)
			select {
			case slots <- struct{}{}:
				workers.Add(1)
				go func() {
					defer workers.Done()
					defer func() { <-slots }()
					uid, peerErr := controlPeerUID(conn)
					if peerErr != nil || !authorizedControlPeer(uid, uint32(os.Geteuid())) {
						_ = conn.Close()
						return
					}
					if admitted != nil {
						admitted()
					}
					handleControl(conn, d, limit, deadline)
				}()
			default:
				_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
				_ = json.NewEncoder(conn).Encode(controlResponse{Error: "recovery busy; retry"})
				_ = conn.Close()
			}
		}
	}()
	return c, nil
}

func (c *localControl) Close() { c.closing.Store(true); _ = c.ln.Close(); <-c.done }

func handleControl(conn net.Conn, d *pipeline.Dispatcher, limit *httpadapter.SignInLimiter, deadline time.Time) {
	defer conn.Close()
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	_ = conn.SetDeadline(deadline)
	line, err := bufio.NewReader(io.LimitReader(conn, controlMax+1)).ReadBytes('\n')
	var req controlRequest
	if err != nil || len(line) > controlMax || json.Unmarshal(line, &req) != nil || strings.TrimSpace(req.Username) == "" {
		_ = json.NewEncoder(conn).Encode(controlResponse{Error: "invalid or oversized request"})
		return
	}
	id, err := uuid.Parse(req.RequestID)
	if err != nil || id[6]>>4 != 7 || id[8]&0xc0 != 0x80 || id.String() != req.RequestID {
		_ = json.NewEncoder(conn).Encode(controlResponse{Error: "invalid request ID"})
		return
	}
	if req.Deadline <= 0 {
		return
	}
	requestedDeadline := time.Unix(0, req.Deadline)
	if requestedDeadline.Before(deadline) {
		var stop context.CancelFunc
		ctx, stop = context.WithDeadline(ctx, requestedDeadline)
		defer stop()
	}
	if ctx.Err() != nil || !time.Now().Before(deadline) || !time.Now().Before(requestedDeadline) {
		return
	}
	payload, err := json.Marshal(struct {
		Username string `json:"username"`
	}{Username: req.Username})
	if err == nil {
		_, err = d.Dispatch(ctx, pipeline.Envelope{CommandID: req.RequestID, Name: org.CmdRecordLocalUnlock, Payload: payload})
	}
	if err != nil {
		_ = json.NewEncoder(conn).Encode(controlResponse{Error: "account lookup or audit failed"})
		return
	}
	if !limit.UnlockUsernameBefore(ctx, req.Username) {
		return
	}
	_ = json.NewEncoder(conn).Encode(controlResponse{OK: true})
}

func unlockSignIn(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("unlock-signin", flag.ContinueOnError)
	fs.SetOutput(stderr)
	data := fs.String("data", envOr("NUCLEUS_DATA_DIR", "data"), "data directory (env NUCLEUS_DATA_DIR)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 || strings.TrimSpace(fs.Arg(0)) == "" {
		return errors.New("unlock-signin: provide one username")
	}
	requestID := uuid.NewV7().String()
	deadline := time.Now().Add(controlTimeout)
	req, err := json.Marshal(controlRequest{Username: fs.Arg(0), RequestID: requestID, Deadline: deadline.UnixNano()})
	if err != nil {
		return err
	}
	if len(req)+1 > controlMax {
		return errors.New("unlock-signin: username is too long")
	}
	var path string
	if os.Geteuid() == 0 {
		path, err = rootControlPath(*data, false)
	} else {
		path, err = safeControlPath(*data, true)
	}
	if err != nil {
		return fmt.Errorf("unlock-signin: recovery unavailable: %w", err)
	}
	conn, err := net.DialTimeout("unix", path, controlTimeout)
	if err != nil {
		return fmt.Errorf("unlock-signin: recovery unavailable: %w", err)
	}
	defer conn.Close()
	_, owner, err := safeDataPath(*data)
	if err != nil {
		return fmt.Errorf("unlock-signin: recovery unavailable: %w", err)
	}
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return errors.New("unlock-signin: invalid control connection")
	}
	uid, err := controlPeerUID(unixConn)
	if os.Geteuid() == 0 {
		owner = 0
	}
	if err != nil || uid != owner {
		return errors.New("unlock-signin: untrusted control server")
	}
	_ = conn.SetDeadline(deadline)
	if _, err := conn.Write(append(req, '\n')); err != nil {
		return fmt.Errorf("unlock-signin: request outcome unknown (request ID %s); check audit log before retrying: %w", requestID, err)
	}
	line, err := bufio.NewReader(io.LimitReader(conn, controlMax+1)).ReadBytes('\n')
	var res controlResponse
	if err != nil || len(line) > controlMax || json.Unmarshal(line, &res) != nil {
		return fmt.Errorf("unlock-signin: no valid response from server; request outcome unknown (request ID %s); check audit log before retrying", requestID)
	}
	if (res.OK && res.Error != "") || (!res.OK && res.Error == "") {
		return fmt.Errorf("unlock-signin: invalid response from server; request outcome unknown (request ID %s); check audit log before retrying", requestID)
	}
	if res.Error != "" {
		return fmt.Errorf("unlock-signin: %s", res.Error)
	}
	fmt.Fprintf(stdout, "Sign-in username lock cleared. Request ID: %s\n", requestID)
	return nil
}
