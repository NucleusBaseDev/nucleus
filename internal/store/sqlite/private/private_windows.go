//go:build windows

package private

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const shareAll = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE

// CurrentUser is the account this process runs as.
func CurrentUser() (*windows.SID, error) {
	u, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("read the running account: %w", err)
	}
	return u.User.Sid, nil
}

// Owner returns the account that owns the open file or folder h, and whether
// this process acts as that account. An elevated administrator's folders are
// often owned by the Administrators group instead of the user, so membership
// of that group counts, but only where it is enabled: a process that isn't
// elevated doesn't act as an administrator.
func Owner(h windows.Handle) (*windows.SID, bool, error) {
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return nil, false, err
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return nil, false, err
	}
	user, err := CurrentUser()
	if err != nil {
		return nil, false, err
	}
	ours, err := actsAs(owner, user, windows.Token(0).IsMember)
	return owner, ours, err
}

func actsAs(owner, user *windows.SID, isMember func(*windows.SID) (bool, error)) (bool, error) {
	if owner == nil {
		return false, nil
	}
	if owner.Equals(user) {
		return true, nil
	}
	if !owner.IsWellKnown(windows.WinBuiltinAdministratorsSid) {
		return false, nil
	}
	return isMember(owner)
}

// AccountName is the account's name for a message, or its SID when it has
// none.
func AccountName(sid *windows.SID) string {
	if sid == nil {
		return "nobody"
	}
	name, domain, _, err := sid.LookupAccount("")
	if err != nil {
		return sid.String()
	}
	if domain == "" {
		return name
	}
	return domain + `\` + name
}

// descriptor makes account the owner and gives full access to it, SYSTEM and
// Administrators only. A folder's entries are inherited by what is created
// inside it, SQLite's side files included.
func descriptor(account *windows.SID, folder bool) (*windows.SECURITY_DESCRIPTOR, error) {
	inherit := ""
	if folder {
		inherit = "OICI"
	}
	return windows.SecurityDescriptorFromString(fmt.Sprintf(
		"O:%[1]sD:P(A;%[2]s;FA;;;%[1]s)(A;%[2]s;FA;;;SY)(A;%[2]s;FA;;;BA)", account, inherit))
}

func attributes(folder bool) (*windows.SecurityAttributes, error) {
	user, err := CurrentUser()
	if err != nil {
		return nil, err
	}
	sd, err := descriptor(user, folder)
	if err != nil {
		return nil, err
	}
	sa := &windows.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(*sa))
	return sa, nil
}

// Mkdir creates dir with the private access list; there is no moment at which
// it has the inherited one. The mode is for Unix.
func Mkdir(dir string, _ os.FileMode) error {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return &os.PathError{Op: "mkdir", Path: dir, Err: err}
	}
	sa, err := attributes(true)
	if err == nil {
		err = windows.CreateDirectory(p, sa)
	}
	if err != nil {
		return &os.PathError{Op: "mkdir", Path: dir, Err: err}
	}
	return nil
}

// MkdirAll creates dir and the missing folders above it, each private. An
// existing folder keeps its access list, as it keeps its mode on Unix.
func MkdirAll(dir string, perm os.FileMode) error {
	if st, err := os.Stat(dir); err == nil {
		if st.IsDir() {
			return nil
		}
		return &os.PathError{Op: "mkdir", Path: dir, Err: windows.ERROR_DIRECTORY}
	}
	if parent := filepath.Dir(dir); parent != dir {
		if err := MkdirAll(parent, perm); err != nil {
			return err
		}
	}
	err := Mkdir(dir, perm)
	if err != nil {
		if st, serr := os.Stat(dir); serr == nil && st.IsDir() {
			return nil
		}
	}
	return err
}

// MkdirTemp creates a new private folder in dir (the temporary folder when
// empty).
func MkdirTemp(dir, prefix string) (string, error) {
	if dir == "" {
		dir = os.TempDir()
	}
	p := filepath.Join(dir, prefix+rand.Text())
	return p, Mkdir(p, 0o700)
}

// OpenFile opens a file as os.OpenFile does; one it creates is private.
// Creating with O_TRUNC or O_APPEND is refused: nothing needs it.
func OpenFile(path string, flag int, perm os.FileMode) (*os.File, error) {
	if flag&os.O_CREATE == 0 {
		return os.OpenFile(path, flag, perm)
	}
	if flag&(os.O_TRUNC|os.O_APPEND) != 0 {
		return nil, &os.PathError{Op: "open", Path: path, Err: errors.ErrUnsupported}
	}
	access := uint32(windows.GENERIC_READ)
	switch {
	case flag&os.O_RDWR != 0:
		access |= windows.GENERIC_WRITE
	case flag&os.O_WRONLY != 0:
		access = windows.GENERIC_WRITE
	}
	disposition := uint32(windows.OPEN_ALWAYS)
	if flag&os.O_EXCL != 0 {
		disposition = windows.CREATE_NEW
	}
	sa, err := attributes(false)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return open(path, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, sa, disposition, windows.FILE_ATTRIBUTE_NORMAL)
}

func open(path string, access, share uint32, sa *windows.SecurityAttributes, disposition, flags uint32) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	h, err := windows.CreateFile(p, access, share, sa, disposition, flags, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(h), path), nil
}

// CreateTemp creates a new private file in dir.
func CreateTemp(dir, prefix string) (*os.File, error) {
	return OpenFile(filepath.Join(dir, prefix+rand.Text()), os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
}

// Restrict replaces the access list of an existing file or folder with the
// private one. Like chmod on Linux, it fails on a file system that can't hold
// permissions, so nothing secret is left readable there.
func Restrict(path string, _ os.FileMode) error {
	f, err := open(path, windows.READ_CONTROL|windows.WRITE_DAC|windows.FILE_READ_ATTRIBUTES, shareAll,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := restrict(windows.Handle(f.Fd())); err != nil {
		return &os.PathError{Op: "restrict", Path: path, Err: err}
	}
	return nil
}

func restrict(h windows.Handle) error {
	if err := checkVolume(h); err != nil {
		return err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil {
		return err
	}
	user, err := CurrentUser()
	if err != nil {
		return err
	}
	sd, err := descriptor(user, info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetSecurityInfo(h, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// checkVolume refuses a drive on which an access list would be lost.
func checkVolume(h windows.Handle) error {
	var flags uint32
	if err := windows.GetVolumeInformationByHandle(h, nil, 0, nil, nil, &flags, nil, 0); err != nil {
		return err
	}
	return keepsPermissions(flags)
}

func keepsPermissions(volumeFlags uint32) error {
	if volumeFlags&windows.FILE_PERSISTENT_ACLS == 0 {
		return errors.New("this drive can't hold permissions (FAT32 and exFAT can't); use a folder on an NTFS or ReFS drive")
	}
	return nil
}

// RestrictExisting makes a folder made by hand private. SQLite's side files
// take their access from the folder on Windows, where on Unix they take the
// database's mode, so private files in an open folder aren't enough. Only the
// folder's owner may do it: the new list names the running account, and would
// lock out another one.
func RestrictExisting(dir string) error {
	f, err := open(dir, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES, shareAll,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := checkVolume(windows.Handle(f.Fd())); err != nil {
		return &os.PathError{Op: "restrict", Path: dir, Err: err}
	}
	owner, ours, err := Owner(windows.Handle(f.Fd()))
	if err != nil {
		return &os.PathError{Op: "read the owner of", Path: dir, Err: err}
	}
	if !ours {
		return fmt.Errorf("%s belongs to %s: run as that account", dir, AccountName(owner))
	}
	return Restrict(dir, 0o700)
}

// Open opens a file for reading without stopping others from replacing or
// deleting it meanwhile, as on Unix.
func Open(path string) (*os.File, error) {
	return open(path, windows.GENERIC_READ, shareAll, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL)
}

// Rename moves a file within its folder, replacing one that readers may hold
// open (through Open). os.Rename refuses that on Windows; os.Root asks for the
// POSIX rename.
func Rename(from, to string) error {
	dir := filepath.Dir(from)
	if filepath.Dir(to) != dir {
		return os.Rename(from, to)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.Rename(filepath.Base(from), filepath.Base(to))
}

// RealPath is the path with every link resolved. Unlike
// filepath.EvalSymlinks it also follows junctions, short names and drives
// made with subst.
func RealPath(path string) (string, error) {
	f, err := open(path, windows.FILE_READ_ATTRIBUTES, shareAll, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := windows.Handle(f.Fd())
	buf := make([]uint16, windows.MAX_PATH)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil {
			return "", &os.PathError{Op: "resolve", Path: path, Err: err}
		}
		if int(n) < len(buf) {
			break
		}
		buf = make([]uint16, n+1)
	}
	p := windows.UTF16ToString(buf)
	if share, ok := strings.CutPrefix(p, `\\?\UNC\`); ok {
		return `\\` + share, nil
	}
	return strings.TrimPrefix(p, `\\?\`), nil
}

// SyncDir flushes dir so a rename or new file inside it survives a crash.
// Windows flushes a folder opened for writing; a file system that has no such
// flush has nothing to wait for.
func SyncDir(dir string) error {
	f, err := open(dir, windows.GENERIC_WRITE, shareAll, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS)
	if err != nil {
		return err
	}
	defer f.Close()
	err = windows.FlushFileBuffers(windows.Handle(f.Fd()))
	if err != nil && !errors.Is(err, errors.ErrUnsupported) && !errors.Is(err, windows.ERROR_INVALID_FUNCTION) {
		return &os.PathError{Op: "sync", Path: dir, Err: err}
	}
	return nil
}
