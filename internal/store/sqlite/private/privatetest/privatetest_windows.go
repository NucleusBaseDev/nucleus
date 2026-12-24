//go:build windows

package privatetest

import (
	"io/fs"
	"os/exec"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// Accounts lists the accounts that the access list of path admits.
func Accounts(t testing.TB, path string) []*windows.SID {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatalf("permissions of %s: %v", path, err)
	}
	dacl, _, err := sd.DACL()
	if err != nil || dacl == nil {
		t.Fatalf("%s has no access list: %v", path, err)
	}
	var out []*windows.SID
	for i := range uint32(dacl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, i, &ace); err != nil {
			t.Fatal(err)
		}
		if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
			t.Fatalf("%s: unexpected entry type %d", path, ace.Header.AceType)
		}
		sid, err := (*windows.SID)(unsafe.Pointer(&ace.SidStart)).Copy()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, sid)
	}
	return out
}

// CheckPrivate fails the test unless path admits the running account, SYSTEM
// and Administrators, and nobody else.
func CheckPrivate(t testing.TB, path string) {
	t.Helper()
	user, err := private.CurrentUser()
	if err != nil {
		t.Fatal(err)
	}
	mine := false
	for _, sid := range Accounts(t, path) {
		switch {
		case sid.Equals(user):
			mine = true
		case sid.IsWellKnown(windows.WinLocalSystemSid), sid.IsWellKnown(windows.WinBuiltinAdministratorsSid):
		default:
			t.Errorf("%s is open to %s", path, private.AccountName(sid))
		}
	}
	if !mine {
		t.Errorf("%s does not admit the running account", path)
	}
}

// CheckTree runs CheckPrivate on dir and all it holds, and returns how many
// files that was.
func CheckTree(t testing.TB, dir string) int {
	t.Helper()
	files := 0
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files++
		}
		CheckPrivate(t, p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// OpenDir is a new folder that every account may use, and so may what is
// created in it: what a folder made by hand at the top of a drive is like.
func OpenDir(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;WD)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	err = windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// Junction makes link a junction to dir, which needs no special rights.
func Junction(t testing.TB, link, dir string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, dir).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
}
