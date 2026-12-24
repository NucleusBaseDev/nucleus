//go:build windows

package main

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/acme/autocert"
	"golang.org/x/sys/windows"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private/privatetest"
)

// Made-up accounts: a test can't create a second one, so the rules are checked
// on descriptors built in memory.
const (
	serverAccount = "S-1-5-21-1-2-3-1001"
	otherAccount  = "S-1-5-21-1-2-3-1002"
)

func TestUntrustedAccess(t *testing.T) {
	const safe = "(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;FA;;;" + serverAccount + ")"
	for name, c := range map[string]struct {
		sddl  string
		risky windows.ACCESS_MASK
		want  string // SID, "" for safe, "error" for a refusal
	}{
		"as serve creates it":               {"D:P" + safe, anyAccess, ""},
		"others may read":                   {"D:P" + safe + "(A;OICI;0x1200a9;;;BU)", changeFolder, ""},
		"others may read the control dir":   {"D:P" + safe + "(A;OICI;0x1200a9;;;BU)", anyAccess, "S-1-5-32-545"},
		"others may modify":                 {"D:" + safe + "(A;OICIID;0x1301bf;;;AU)", changeFolder, "S-1-5-11"},
		"others may add files":              {"D:P" + safe + "(A;CI;0x2;;;BU)", changeFolder, "S-1-5-32-545"},
		"others may add files to a parent":  {"D:P" + safe + "(A;CI;0x6;;;BU)", changeParent, ""},
		"others may modify a parent":        {"D:P" + safe + "(A;;0x1301bf;;;AU)", parentRights(`D:\data`), "S-1-5-11"},
		"a second drive's default":          {"D:P" + safe + "(A;;0x1301bf;;;AU)", parentRights(`D:\`), ""},
		"others may replace in a root":      {"D:P" + safe + "(A;;FA;;;AU)", parentRights(`D:\`), "S-1-5-11"},
		"others may delete from a parent":   {"D:P" + safe + "(A;;0x40;;;WD)", changeParent, "S-1-1-0"},
		"one other account":                 {"D:P" + safe + "(A;;FA;;;" + otherAccount + ")", changeFolder, otherAccount},
		"generic write":                     {"D:P" + safe + "(A;;GW;;;BU)", changeFolder, "S-1-5-32-545"},
		"generic all on a parent":           {"D:P" + safe + "(A;;GA;;;BU)", changeParent, "S-1-5-32-545"},
		"only for what is created inside":   {"D:P" + safe + "(A;OICIIO;GA;;;AU)", changeFolder, ""},
		"creator owner and owner rights":    {"D:P" + safe + "(A;OICI;FA;;;CO)(A;OICI;FA;;;OW)", changeFolder, ""},
		"app packages":                      {"D:P" + safe + "(A;OICI;FA;;;AC)", changeFolder, ""},
		"a deny entry doesn't make it safe": {"D:P(D;;FA;;;BU)" + safe + "(A;;FA;;;BU)", changeFolder, "S-1-5-32-545"},
		"Windows' installer":                {"D:P" + safe + "(A;;FA;;;" + trustedInstaller + ")", changeParent, ""},
		"no list at all":                    {"O:SY", changeFolder, "error"},
		"an entry of unknown type":          {"D:P" + safe + "(OA;;WP;bf967aba-0de6-11d0-a285-00aa003049e2;;BU)", changeFolder, "error"},
		"an empty list":                     {"D:P", changeFolder, ""},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := untrustedAccess(parseSD(t, c.sddl), parseSID(t, serverAccount), c.risky)
			switch {
			case c.want == "error":
				if err == nil {
					t.Fatalf("accepted, %v", got)
				}
			case err != nil:
				t.Fatal(err)
			case c.want == "" && got != nil, c.want != "" && (got == nil || got.String() != c.want):
				t.Fatalf("got %v, want %q", got, c.want)
			}
		})
	}
}

func TestDataPathChecksTheFolder(t *testing.T) {
	dir := controlTempDir(t, "nuc-path-")
	if _, err := safeDataPath(dir); err != nil {
		t.Fatalf("a folder serve created: %v", err)
	}
	allow(t, dir, "(A;OICI;0x1200a9;;;BU)")
	if _, err := safeDataPath(dir); err != nil {
		t.Fatalf("a folder others can read, as 0755 on Linux: %v", err)
	}
	allow(t, dir, "(A;OICI;0x1301bf;;;BU)")
	if _, err := safeDataPath(dir); err == nil || !strings.Contains(err.Error(), "can change it") {
		t.Fatalf("a folder others can change: %v", err)
	}
	if _, err := safeDataPath(filepath.Join(dir, "missing")); !os.IsNotExist(err) {
		t.Fatalf("a missing folder: %v", err)
	}
}

func TestDataPathChecksParents(t *testing.T) {
	parent := controlTempDir(t, "nuc-parent-")
	data := filepath.Join(parent, "data")
	if err := private.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := safeDataPath(data); err != nil {
		t.Fatal(err)
	}
	// Adding entries beside it is harmless, as in C:\.
	allow(t, parent, "(A;;0x1200af;;;AU)")
	if _, err := safeDataPath(data); err != nil {
		t.Fatalf("under a folder others can add to: %v", err)
	}
	allow(t, parent, "(A;OICI;0x1301bf;;;AU)")
	if _, err := safeDataPath(data); err == nil || !strings.Contains(err.Error(), filepath.Base(parent)) {
		t.Fatalf("under a folder others can replace: %v", err)
	}
	// Through a junction, the folders it leads to are the ones that count.
	link := filepath.Join(controlTempDir(t, "nuc-link-"), "link")
	privatetest.Junction(t, link, data)
	if _, err := safeDataPath(link); err == nil {
		t.Fatal("a junction hid the unsafe parent")
	}
}

func TestControlFolderMustNotBeALink(t *testing.T) {
	data := controlTempDir(t, "nuc-link-")
	privatetest.Junction(t, filepath.Join(data, controlDir), controlTempDir(t, "nuc-target-"))
	if _, err := listenControl(data); err == nil || !strings.Contains(err.Error(), "not a plain folder") {
		t.Fatalf("a junction as control folder: %v", err)
	}
}

func TestBackupRefusesOtherOwnerOnWindows(t *testing.T) {
	out := t.TempDir()
	var stdout, stderr bytes.Buffer
	// Owned by Windows' installer, whoever runs the test.
	code := run([]string{"backup", "--data", os.Getenv("SystemRoot"), "--out", out}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "run as the owner of") {
		t.Fatalf("code %d stderr %q", code, stderr.String())
	}
	if es, err := os.ReadDir(out); err != nil || len(es) != 0 {
		t.Fatalf("a refused backup wrote %d entries, %v", len(es), err)
	}
	if err := ownerError("data", parseSID(t, "S-1-5-32-544"), false); err == nil || !strings.Contains(err.Error(), "Run as administrator") {
		t.Fatalf("a folder of the administrators: %v", err)
	}
	if err := ownerError("data", parseSID(t, serverAccount), false); err == nil || !strings.Contains(err.Error(), "runas /user:"+serverAccount) {
		t.Fatalf("another account's folder: %v", err)
	}
}

// The files serve keeps outside the database are the owner's only, even in a
// folder made by hand that is open to all.
func TestServeFilesArePrivate(t *testing.T) {
	open := privatetest.OpenDir(t)
	unlock, err := lockDataDir(open)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	privatetest.CheckPrivate(t, filepath.Join(open, ".lock"))

	certs := filepath.Join(open, "certs")
	if err := (certCache{autocert.DirCache(certs)}).Put(context.Background(), "nucleus.example.com", []byte("key")); err != nil {
		t.Fatal(err)
	}
	if n := privatetest.CheckTree(t, certs); n != 1 {
		t.Fatalf("certs holds %d files", n)
	}

	backups := privatetest.OpenDir(t)
	service := &backupService{ctx: context.Background(), parent: backups, data: newDataDir(t), log: slog.New(slog.DiscardHandler)}
	cfg := httpadapter.BackupS3Input{Endpoint: "https://objects.example.com", Region: "us-east-1", Bucket: "backups", AccessKey: "fixture-id", SecretKey: "fixture-secret"}
	if _, err := service.SaveS3(cfg); err != nil {
		t.Fatal(err)
	}
	privatetest.CheckPrivate(t, filepath.Join(backups, s3SettingsFilename))
	if _, err := service.Start("local"); err != nil {
		t.Fatal(err)
	}
	service.wait()
	status, err := service.Status()
	if err != nil || status.Run == nil || status.Run.Status != "completed" {
		t.Fatalf("local backup = %+v, %v", status.Run, err)
	}
	privatetest.CheckTree(t, filepath.Join(backups, status.Run.SetName))
}

func TestBackupSettingsRejectAJunctionIntoLiveData(t *testing.T) {
	data := t.TempDir()
	link := filepath.Join(t.TempDir(), "linked")
	privatetest.Junction(t, link, data)
	service := &backupService{data: data, parent: filepath.Join(link, "uncreated")}
	if _, err := service.backupDirectory(); err == nil || !strings.Contains(err.Error(), "outside the live data") {
		t.Fatalf("a junction into the data folder: %v", err)
	}
}
