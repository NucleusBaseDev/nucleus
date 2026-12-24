//go:build !windows

// The Unix control channel: a socket in a private folder, trusted through
// file ownership and peer credentials.

package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const controlSocket = "unlock.sock"

// Root cannot trust a directory controlled by the data owner to identify the
// running service. Root-run services put their socket in a root-only directory.
var rootControlBase = "/var/run/nucleus-control"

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

// controlPeerAllowed reports whether the process at the other end of conn
// may use the control channel.
func controlPeerAllowed(conn net.Conn) bool {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return false
	}
	uid, err := controlPeerUID(unixConn)
	return err == nil && authorizedControlPeer(uid, uint32(os.Geteuid()))
}

// listenControl opens the control socket of the server that owns data.
func listenControl(data string) (net.Listener, error) {
	path, err := newControlPath(data)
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
	return ln, nil
}

// newControlPath is where the server may put its socket, with the folder that
// holds it created.
func newControlPath(data string) (string, error) {
	if os.Geteuid() == 0 {
		return rootControlPath(data, true)
	}
	abs, _, err := safeDataPath(data)
	if err != nil {
		return "", err
	}
	if err := os.Mkdir(filepath.Join(abs, controlDir), 0o700); err != nil && !os.IsExist(err) {
		return "", err
	}
	return safeControlPath(data, false)
}

// dialControl connects to the server that owns data and checks that it runs
// as the account it should.
func dialControl(data string, _ time.Time) (net.Conn, error) {
	var path string
	var err error
	if os.Geteuid() == 0 {
		path, err = rootControlPath(data, false)
	} else {
		path, err = safeControlPath(data, true)
	}
	if err != nil {
		return nil, fmt.Errorf("recovery unavailable: %w", err)
	}
	conn, err := net.DialTimeout("unix", path, controlTimeout)
	if err != nil {
		return nil, fmt.Errorf("recovery unavailable: %w", err)
	}
	if err := checkControlServer(conn, data); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

func checkControlServer(conn net.Conn, data string) error {
	_, owner, err := safeDataPath(data)
	if err != nil {
		return fmt.Errorf("recovery unavailable: %w", err)
	}
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return errors.New("invalid control connection")
	}
	uid, err := controlPeerUID(unixConn)
	if os.Geteuid() == 0 {
		owner = 0
	}
	if err != nil || uid != owner {
		return errors.New("untrusted control server")
	}
	return nil
}
