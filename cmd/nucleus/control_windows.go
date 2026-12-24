//go:build windows

// The Windows control channel: a named pipe that only the server's own
// account can open. Each end checks the other's account: the server from the
// connection's token, the client from the pipe's owner.

package main

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// controlPipeFile, in the private control folder, holds the pipe's name. The
// name has a random part, new at each start, so another account can't take it
// before the server does and so block recovery.
const controlPipeFile = "unlock.pipe"

const pipeBuffer = 4096

var procImpersonateNamedPipeClient = windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateNamedPipeClient")

// pipePrefix ties a pipe to its data folder, so the control folder of a copied
// data folder doesn't lead to the original's server.
func pipePrefix(abs string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(abs)))
	return fmt.Sprintf(`\\.\pipe\nucleus-control-%x-`, sum[:12])
}

// safeControlDir checks the data folder and, inside it, the control folder:
// a real folder of ours that no other account can even read.
func safeControlDir(data string, create bool) (abs, dir string, err error) {
	abs, err = safeDataPath(data)
	if err != nil {
		return "", "", err
	}
	dir = filepath.Join(abs, controlDir)
	if create {
		if err := private.Mkdir(dir, 0o700); err != nil && !os.IsExist(err) {
			return "", "", err
		}
	}
	user, err := private.CurrentUser()
	if err != nil {
		return "", "", err
	}
	err = checkFolder(dir, user, anyAccess, true)
	if errors.Is(err, os.ErrNotExist) {
		err = errNoServer(data) // it makes the folder when it starts
	}
	if err != nil {
		return "", "", err
	}
	return abs, dir, nil
}

// pipeListener accepts connections on the control pipe. One instance of the
// pipe always waits for a client, so the name is never free while it runs.
type pipeListener struct {
	name    string
	file    string
	sa      *windows.SecurityAttributes
	closing windows.Handle // event, set by Close
	once    sync.Once

	mu     sync.Mutex // held while Accept waits
	next   windows.Handle
	closed bool
}

func listenControl(data string) (net.Listener, error) {
	abs, dir, err := safeControlDir(data, true)
	if err != nil {
		return nil, err
	}
	user, err := private.CurrentUser()
	if err != nil {
		return nil, err
	}
	l, err := listenPipe(pipePrefix(abs)+strings.ToLower(rand.Text()), user)
	if err != nil {
		return nil, err
	}
	// The exclusive data lock proves a file left here is stale.
	l.file = filepath.Join(dir, controlPipeFile)
	if err := writePipeName(l.file, l.name); err != nil {
		_ = l.Close()
		return nil, err
	}
	return l, nil
}

func writePipeName(path, name string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	f, err := private.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(name)
	return errors.Join(err, f.Close())
}

// listenPipe creates the pipe. Its access list admits the server's account
// and nobody else: Linux also lets root connect, but unlock-signin there
// refuses to trust another account's server, so SYSTEM and administrators
// would gain nothing here either. An administrator runs the command as the
// server's account.
func listenPipe(name string, user *windows.SID) (*pipeListener, error) {
	sd, err := windows.SecurityDescriptorFromString(fmt.Sprintf("O:%[1]sD:P(A;;FA;;;%[1]s)", user))
	if err != nil {
		return nil, err
	}
	l := &pipeListener{name: name, sa: &windows.SecurityAttributes{SecurityDescriptor: sd}}
	l.sa.Length = uint32(unsafe.Sizeof(*l.sa))
	// Fails when any process already has a pipe of this name.
	if l.next, err = l.instance(windows.FILE_FLAG_FIRST_PIPE_INSTANCE); err != nil {
		return nil, err
	}
	if l.closing, err = windows.CreateEvent(nil, 1, 0, nil); err != nil {
		_ = windows.CloseHandle(l.next)
		return nil, err
	}
	return l, nil
}

func (l *pipeListener) instance(flags uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(l.name)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateNamedPipe(name, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_OVERLAPPED|flags,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS,
		windows.PIPE_UNLIMITED_INSTANCES, pipeBuffer, pipeBuffer, 0, l.sa)
	if err != nil {
		return 0, &os.PathError{Op: "create", Path: l.name, Err: err}
	}
	return h, nil
}

// Accept waits for a client, and opens the next instance before handing this
// one over.
func (l *pipeListener) Accept() (net.Conn, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.next == 0 {
		return nil, net.ErrClosed
	}
	if err := l.waitClient(l.next); err != nil {
		return nil, err
	}
	h := l.next
	var err error
	if l.next, err = l.instance(0); err != nil {
		_ = windows.CloseHandle(h)
		return nil, err
	}
	return pipeConn{os.NewFile(uintptr(h), l.name)}, nil
}

func (l *pipeListener) waitClient(h windows.Handle) error {
	event, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(event)
	// Windows writes to it until the wait ends, so it must not move.
	ov := &windows.Overlapped{HEvent: event}
	var pin runtime.Pinner
	pin.Pin(ov)
	defer pin.Unpin()
	for {
		err := windows.ConnectNamedPipe(h, ov)
		switch {
		case err == nil, errors.Is(err, windows.ERROR_PIPE_CONNECTED):
			return nil
		case errors.Is(err, windows.ERROR_NO_DATA):
			// A client came and left; make the instance free again.
			if err := windows.DisconnectNamedPipe(h); err != nil {
				return err
			}
			continue
		case !errors.Is(err, windows.ERROR_IO_PENDING):
			return err
		}
		which, waitErr := windows.WaitForMultipleObjects([]windows.Handle{l.closing, event}, false, windows.INFINITE)
		if waitErr != nil || which == windows.WAIT_OBJECT_0 {
			_ = windows.CancelIoEx(h, ov) // it may have just ended by itself
			var n uint32
			_ = windows.GetOverlappedResult(h, ov, &n, true) // only waits until ov is unused
			if waitErr != nil {
				return waitErr
			}
			return net.ErrClosed
		}
		var n uint32
		return windows.GetOverlappedResult(h, ov, &n, false)
	}
}

// Close ends a waiting Accept and removes the pipe.
func (l *pipeListener) Close() error {
	l.once.Do(func() {
		_ = windows.SetEvent(l.closing) // a valid event can always be set
		l.mu.Lock()
		defer l.mu.Unlock()
		l.closed = true
		if l.next != 0 {
			_ = windows.CloseHandle(l.next)
		}
		_ = windows.CloseHandle(l.closing)
		if l.file != "" {
			_ = os.Remove(l.file) // a stale name is replaced at the next start
		}
	})
	return nil
}

func (l *pipeListener) Addr() net.Addr { return pipeAddr(l.name) }

type pipeAddr string

func (pipeAddr) Network() string  { return "pipe" }
func (a pipeAddr) String() string { return string(a) }

// pipeConn is one end of a connected pipe; os.File gives it reads, writes and
// deadlines.
type pipeConn struct{ *os.File }

func (c pipeConn) LocalAddr() net.Addr  { return pipeAddr(c.Name()) }
func (c pipeConn) RemoteAddr() net.Addr { return pipeAddr(c.Name()) }

// handle runs f with the pipe's handle, which stays open meanwhile.
func (c pipeConn) handle(f func(windows.Handle) error) error {
	raw, err := c.SyscallConn()
	if err != nil {
		return err
	}
	var ferr error
	if err := raw.Control(func(fd uintptr) { ferr = f(windows.Handle(fd)) }); err != nil {
		return err
	}
	return ferr
}

// controlPeerAllowed reports whether the client runs as the server's account.
// It must be called on a goroutine that ends with the connection, see
// pipeClient.
func controlPeerAllowed(conn net.Conn) bool {
	c, ok := conn.(pipeConn)
	if !ok {
		return false
	}
	user, err := private.CurrentUser()
	if err != nil {
		return false
	}
	var client *windows.SID
	err = c.handle(func(h windows.Handle) error {
		client, err = pipeClient(h)
		return err
	})
	return err == nil && client.Equals(user)
}

// pipeClient is the account at the other end, read from the token the
// connection itself carries. A process id would not do: it can belong to
// another process by the time it is looked up.
func pipeClient(h windows.Handle) (*windows.SID, error) {
	runtime.LockOSThread()
	if ok, _, err := procImpersonateNamedPipeClient.Call(uintptr(h)); ok == 0 {
		runtime.UnlockOSThread()
		return nil, err
	}
	var token windows.Token
	// As self: the client's token may only be read, not used.
	err := windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &token)
	if rerr := windows.RevertToSelf(); rerr != nil {
		// The thread stays locked, so Go ends it with this goroutine and no
		// other code runs as the client.
		if err == nil {
			_ = token.Close()
		}
		return nil, rerr
	}
	runtime.UnlockOSThread()
	if err != nil {
		return nil, err
	}
	defer token.Close()
	u, err := token.GetTokenUser()
	if err != nil {
		return nil, err
	}
	return u.User.Sid.Copy()
}

// dialControl connects to the server that owns data, and checks that the pipe
// belongs to the running account before anything is sent.
func dialControl(data string, deadline time.Time) (net.Conn, error) {
	name, err := readPipeName(data)
	if err != nil {
		return nil, fmt.Errorf("recovery unavailable: %w", err)
	}
	conn, err := dialPipe(name, deadline)
	if errors.Is(err, os.ErrNotExist) {
		err = errNoServer(data)
	}
	if err != nil {
		return nil, fmt.Errorf("recovery unavailable: %w", err)
	}
	user, err := private.CurrentUser()
	if err == nil {
		err = conn.handle(func(h windows.Handle) error { return checkPipeOwner(h, user) })
	}
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

func errNoServer(data string) error {
	return fmt.Errorf("no running server uses the data folder %s", data)
}

// readPipeName reads the name the running server left in its control folder.
func readPipeName(data string) (string, error) {
	abs, dir, err := safeControlDir(data, false)
	if err != nil {
		return "", err
	}
	f, err := private.Open(filepath.Join(dir, controlPipeFile))
	if os.IsNotExist(err) {
		return "", errNoServer(data)
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 256))
	if err != nil {
		return "", err
	}
	random, ok := strings.CutPrefix(string(b), pipePrefix(abs))
	if !ok || random == "" || strings.ContainsAny(random, `\/`) {
		return "", fmt.Errorf("%s does not name this data folder's server", f.Name())
	}
	return string(b), nil
}

// dialPipe opens the pipe. The server can identify this process but not act
// as it.
func dialPipe(name string, deadline time.Time) (pipeConn, error) {
	p, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return pipeConn{}, err
	}
	for {
		h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
			windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
		if err == nil {
			return pipeConn{os.NewFile(uintptr(h), name)}, nil
		}
		// Busy only until the server has opened its next instance.
		if !errors.Is(err, windows.ERROR_PIPE_BUSY) || !time.Now().Before(deadline) {
			return pipeConn{}, &os.PathError{Op: "open", Path: name, Err: err}
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// checkPipeOwner refuses a pipe another account made. Windows lets a process
// name only itself (or a group it may assign) as an owner, so the owner is
// proof of who the server is.
func checkPipeOwner(h windows.Handle, want *windows.SID) error {
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return errors.New("untrusted control server")
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil || !owner.Equals(want) {
		return errors.New("untrusted control server")
	}
	return nil
}
