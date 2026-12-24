//go:build windows

package private

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func testSID(t *testing.T, s string) *windows.SID {
	t.Helper()
	sid, err := windows.StringToSid(s)
	if err != nil {
		t.Fatal(err)
	}
	return sid
}

// Made-up accounts: a test can't create a second one.
const (
	accountA = "S-1-5-21-1-2-3-1001"
	accountB = "S-1-5-21-1-2-3-1002"
	admins   = "S-1-5-32-544"
)

func TestActsAs(t *testing.T) {
	for name, c := range map[string]struct {
		owner, user string
		elevated    bool
		want        bool
	}{
		"own folder":                              {accountA, accountA, false, true},
		"another account's folder":                {accountB, accountA, false, false},
		"another account's, as administrator":     {accountB, accountA, true, false},
		"administrators' folder, elevated":        {admins, accountA, true, true},
		"administrators' folder, not elevated":    {admins, accountA, false, false},
		"SYSTEM's folder, as administrator":       {"S-1-5-18", accountA, true, false},
		"SYSTEM's own":                            {"S-1-5-18", "S-1-5-18", true, true},
		"a virtual account's own":                 {"S-1-5-80-1-2-3-4-5", "S-1-5-80-1-2-3-4-5", false, true},
		"another virtual account's":               {"S-1-5-80-1-2-3-4-5", "S-1-5-80-1-2-3-4-6", false, false},
		"LocalService does not own a user folder": {accountA, "S-1-5-19", false, false},
	} {
		got, err := actsAs(testSID(t, c.owner), testSID(t, c.user), func(*windows.SID) (bool, error) { return c.elevated, nil })
		if err != nil || got != c.want {
			t.Errorf("%s: %v %v, want %v", name, got, err, c.want)
		}
	}
	if ok, err := actsAs(nil, testSID(t, accountA), nil); ok || err != nil {
		t.Errorf("no owner: %v %v", ok, err)
	}
}

// The access list is the same for every kind of account a server can run as.
func TestDescriptorNamesTheAccount(t *testing.T) {
	for _, account := range []string{accountA, "S-1-5-18", "S-1-5-19", "S-1-5-20", "S-1-5-80-1-2-3-4-5"} {
		sid := testSID(t, account)
		sd, err := descriptor(sid, true)
		if err != nil {
			t.Fatalf("%s: %v", account, err)
		}
		if owner, _, err := sd.Owner(); err != nil || !owner.Equals(sid) {
			t.Errorf("%s: owner %v %v", account, owner, err)
		}
		if control, _, err := sd.Control(); err != nil || control&windows.SE_DACL_PROTECTED == 0 {
			t.Errorf("%s: the list would inherit: %v", account, err)
		}
		if dacl, _, err := sd.DACL(); err != nil || dacl.AceCount != 3 {
			t.Errorf("%s: list %v %v", account, dacl, err)
		}
	}
}

func TestKeepsPermissions(t *testing.T) {
	if err := keepsPermissions(windows.FILE_PERSISTENT_ACLS | 1); err != nil {
		t.Fatal(err)
	}
	if err := keepsPermissions(1); err == nil || !strings.Contains(err.Error(), "NTFS") {
		t.Fatalf("a FAT drive: %v", err)
	}
}
