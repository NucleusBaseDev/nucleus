//go:build windows

// Who owns and who can change the data folder on Windows: the counterpart of
// the uid and mode checks in control_unix.go.

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// The rights that let an account replace something, as write permission on a
// folder does on Unix.
const (
	fileDeleteChild = 0x40 // FILE_DELETE_CHILD, missing from x/sys

	// changeParent replaces a folder on the way to the data folder. Adding
	// entries beside it, which every user may do in C:\, is harmless: like a
	// sticky folder on Unix.
	changeParent = fileDeleteChild | windows.DELETE | windows.WRITE_DAC | windows.WRITE_OWNER
	// changeFolder also adds files to the folder, or turns it into a link.
	changeFolder = changeParent | windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA | windows.FILE_WRITE_ATTRIBUTES
	// anyAccess is every right, reading included.
	anyAccess = ^windows.ACCESS_MASK(0)
)

// Entry types of an access list (winnt.h); x/sys names only the first two.
const (
	aceAllowed          = 0
	aceDenied           = 1
	aceDeniedObject     = 6
	aceAllowedCallback  = 9
	aceDeniedCallback   = 10
	aceDeniedCallbackOb = 12
)

// trustedInstaller owns C:\ and the Windows folders.
const trustedInstaller = "S-1-5-80-956008885-3418522649-1831038044-1853292631-2271478464"

// controlTrustedAbove ends the check of parent folders at this folder. Only
// tests set it: the machine's temporary folder may be open to other accounts.
var controlTrustedAbove string

// safeDataPath returns the data folder's real path after checking, as on
// Unix, that the running account owns it and that no other account can replace
// it or a folder above it. SYSTEM and administrators are trusted like root.
func safeDataPath(data string) (string, error) {
	abs, err := filepath.Abs(data)
	if err != nil {
		return "", err
	}
	// Follow junctions and symlinks first, then look at the folders the path
	// really goes through.
	abs, err = private.RealPath(abs)
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(abs, `\\`) {
		return "", fmt.Errorf("unsafe control path: %s is on a network share; keep the data folder on a local drive", abs)
	}
	user, err := private.CurrentUser()
	if err != nil {
		return "", err
	}
	if err := checkFolder(abs, user, changeFolder, true); err != nil {
		return "", err
	}
	for p := filepath.Dir(abs); !strings.EqualFold(p, controlTrustedAbove); p = filepath.Dir(p) {
		if err := checkFolder(p, user, parentRights(p), false); err != nil {
			return "", err
		}
		if p == filepath.Dir(p) {
			break
		}
	}
	return abs, nil
}

// parentRights are the rights that let an account replace what is in the
// parent folder p. Windows gives every user DELETE on the root of a second
// drive, where it does nothing: a root can't be deleted or renamed.
func parentRights(p string) windows.ACCESS_MASK {
	if p == filepath.Dir(p) {
		return changeParent &^ windows.DELETE
	}
	return changeParent
}

// checkFolder checks one folder itself, never what a link there points to:
// its owner, and that only trusted accounts have the rights in risky.
func checkFolder(path string, user *windows.SID, risky windows.ACCESS_MASK, ownerOnly bool) error {
	h, err := openFolder(path)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	var tag struct{ attributes, reparse uint32 }
	if err := windows.GetFileInformationByHandleEx(h, windows.FileAttributeTagInfo, (*byte)(unsafe.Pointer(&tag)), uint32(unsafe.Sizeof(tag))); err != nil {
		return &os.PathError{Op: "read", Path: path, Err: err}
	}
	if tag.attributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 || isLink(tag.attributes, tag.reparse) {
		return fmt.Errorf("unsafe control path: %s is not a plain folder", path)
	}
	owner, ours, err := private.Owner(h)
	if err != nil {
		return &os.PathError{Op: "read the owner of", Path: path, Err: err}
	}
	if ownerOnly && !ours {
		return fmt.Errorf("%s belongs to %s, not to the account running this command (%s)",
			path, private.AccountName(owner), private.AccountName(user))
	}
	if !ours && !trustedAccount(owner, user) {
		return fmt.Errorf("unsafe control path owner: %s belongs to %s", path, private.AccountName(owner))
	}
	sd, err := windows.GetSecurityInfo(h, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return &os.PathError{Op: "read the permissions of", Path: path, Err: err}
	}
	other, err := untrustedAccess(sd, user, risky)
	if err != nil {
		return fmt.Errorf("unsafe control path: %s: %w", path, err)
	}
	if other != nil {
		what := "can change it"
		if risky == anyAccess {
			what = "has access to it"
		}
		return fmt.Errorf("unsafe control path: %s: %s %s; the README section \"Run on Windows\" shows how to fix its permissions",
			path, private.AccountName(other), what)
	}
	return nil
}

// openFolder opens the folder, or the link, that path names.
func openFolder(path string) (windows.Handle, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	h, err := windows.CreateFile(p, windows.READ_CONTROL|windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return 0, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return h, nil
}

// isLink reports a symlink or junction. Other reparse points, such as a cloud
// drive's folders, name themselves and not another place.
func isLink(attributes, tag uint32) bool {
	const nameSurrogate = 0x20000000
	return attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 && tag&nameSurrogate != 0
}

// trustedAccount reports the accounts that need no permission to reach the
// data (SYSTEM, administrators, Windows' own installer) and the server's own.
func trustedAccount(sid, user *windows.SID) bool {
	if sid == nil {
		return false
	}
	return sid.Equals(user) ||
		sid.IsWellKnown(windows.WinLocalSystemSid) ||
		sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) ||
		sid.String() == trustedInstaller
}

// harmlessEntry reports entries that give no other account access:
// the folder's owner (OWNER RIGHTS), the CREATOR OWNER placeholder, and app
// packages and their capabilities (S-1-15-...), which narrow what a sandboxed
// app may do for a user who needs access of their own as well.
func harmlessEntry(sid *windows.SID) bool {
	s := sid.String()
	return s == "S-1-3-0" || s == "S-1-3-4" || strings.HasPrefix(s, "S-1-15-2-") || strings.HasPrefix(s, "S-1-15-3-")
}

// untrustedAccess returns the first account outside the trusted ones that sd
// gives any right in risky. Deny entries are not weighed against it: a folder
// that needs one to be safe is reported.
func untrustedAccess(sd *windows.SECURITY_DESCRIPTOR, user *windows.SID, risky windows.ACCESS_MASK) (*windows.SID, error) {
	dacl, _, err := sd.DACL()
	if errors.Is(err, windows.ERROR_OBJECT_NOT_FOUND) || (err == nil && dacl == nil) {
		return nil, errors.New("it has no permissions set, so everyone can change it")
	}
	if err != nil {
		return nil, err
	}
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			return nil, err
		}
		if ace.Header.AceFlags&windows.INHERIT_ONLY_ACE != 0 {
			continue // for what is created inside, not for the folder
		}
		switch ace.Header.AceType {
		case aceAllowed, aceAllowedCallback:
		case aceDenied, aceDeniedObject, aceDeniedCallback, aceDeniedCallbackOb:
			continue
		default:
			return nil, fmt.Errorf("it has a permission entry of unknown type %d", ace.Header.AceType)
		}
		sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
		if fileRights(ace.Mask)&risky == 0 || trustedAccount(sid, user) || harmlessEntry(sid) {
			continue
		}
		return sid.Copy()
	}
	return nil, nil
}

// fileRights spells out the generic rights an entry may hold.
func fileRights(m windows.ACCESS_MASK) windows.ACCESS_MASK {
	if m&windows.GENERIC_ALL != 0 {
		m |= windows.STANDARD_RIGHTS_REQUIRED | windows.SYNCHRONIZE | 0x1ff // FILE_ALL_ACCESS
	}
	if m&windows.GENERIC_WRITE != 0 {
		m |= windows.FILE_GENERIC_WRITE
	}
	return m
}

// checkOwner refuses a backup run by another account than the data folder's
// owner, as on Unix: reading a database can create side files, and the server
// must be able to open them.
func checkOwner(dataDir string) error {
	real, err := private.RealPath(dataDir)
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	h, err := openFolder(real)
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	defer windows.CloseHandle(h)
	owner, ours, err := private.Owner(h)
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	return ownerError(dataDir, owner, ours)
}

func ownerError(dataDir string, owner *windows.SID, ours bool) error {
	name := private.AccountName(owner)
	switch {
	case ours:
		return nil
	case owner != nil && owner.IsWellKnown(windows.WinBuiltinAdministratorsSid):
		return fmt.Errorf("backup: run as the owner of %s (%s): open the terminal with Run as administrator", dataDir, name)
	default:
		return fmt.Errorf("backup: run as the owner of %s (%s), for example with runas /user:%s", dataDir, name, name)
	}
}
