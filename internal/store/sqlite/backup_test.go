package sqlite

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func TestBackupAndRestoreRoundTrip(t *testing.T) {
	e := newBackupEnv(t)
	active, trashed := e.populate()
	set := mustBackup(t, e.dir, t.TempDir())
	checkSetContents(t, set, []string{
		"certs/acme_account+key", "certs/nucleus.example.com", "instance.db",
		"orgs/" + active.id + "/files/" + e.blob, "orgs/" + active.id + ".db", "orgs/" + trashed.id + ".db",
		"pages/Acme/Acme/Spec.md", "pages/README.md",
	})

	dst := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, ".lock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	before := tableCounts(t, e.dir)
	if before["instance.db"]["access_token"] != 1 || before["orgs/"+active.id+".db"]["version"] == 0 {
		t.Fatalf("fixture counts = %v", before)
	}
	if err := Restore(context.Background(), set, dst); err != nil {
		t.Fatal(err)
	}
	checkModes(t, dst)
	checkSameData(t, e.dir, dst)
	b, err := os.ReadFile(filepath.Join(dst, "orgs", active.id, "files", e.blob))
	if err != nil || string(b) != "attachment bytes" {
		t.Fatalf("attachment = %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(dst, "orgs", trashed.id, "files")); err != nil {
		t.Fatalf("trashed org files/ folder: %v", err)
	}
	checkServes(t, e, dst, active)
}

// checkSetContents checks the set's name, modes and manifest, and that it
// holds the files want.
func checkSetContents(t *testing.T, set string, want []string) {
	t.Helper()
	if _, err := time.Parse(SetNameLayout, filepath.Base(set)); err != nil {
		t.Fatalf("set name %q: %v", filepath.Base(set), err)
	}
	if st, _ := os.Stat(set); runtime.GOOS != "windows" && st.Mode().Perm() != 0o700 {
		t.Fatalf("set mode %v", st.Mode().Perm())
	}
	checkModes(t, set)
	man, err := ReadManifest(set)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range man.Files {
		paths = append(paths, f.Path)
		if f.Kind != "" && (f.UserVersion == nil || *f.UserVersion == 0) {
			t.Errorf("%s: user_version missing", f.Path)
		}
	}
	sort.Strings(want)
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("set files = %q\nwant %q", paths, want)
	}
	if man.ManifestVersion != 2 || man.Version != "v-test" || man.CreatedAt == "" {
		t.Fatalf("manifest = %+v", man)
	}
}

// checkSameData checks that every table of a restored folder holds the live
// folder's rows, except the data epoch, which a restore renews.
func checkSameData(t *testing.T, live, restored string) {
	t.Helper()
	if before, after := tableCounts(t, live), tableCounts(t, restored); !reflect.DeepEqual(before, after) {
		t.Fatalf("restored counts differ:\nbefore %v\nafter  %v", before, after)
	}
	a, b := tableHashes(t, live), tableHashes(t, restored)
	delete(a["instance.db"], "data_epoch")
	delete(b["instance.db"], "data_epoch")
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("restored content differs:\nlive     %v\nrestored %v", a, b)
	}
}

// checkServes checks that the folder restored from populate's data serves:
// it opens, migrates nothing new, reads, and has a new data epoch.
func checkServes(t *testing.T, e *backupEnv, dst string, active fixtureOrg) {
	t.Helper()
	m2, err := Open(context.Background(), dst, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	initial, stamp, err := e.m.DataEpoch(t.Context())
	if err != nil || !stamp.IsZero() || initial == "" {
		t.Fatalf("initial epoch %s %v %v", initial, stamp, err)
	}
	epoch, stamp, err := m2.DataEpoch(t.Context())
	if err != nil || stamp.IsZero() || epoch == initial || len(epoch) != 36 || epoch[14] != '7' {
		t.Fatalf("restored epoch %s %v %v", epoch, stamp, err)
	}
	if n := count(t, m2, pipeline.OrgFile(active.id), `SELECT count(*) FROM page`); n != 1 {
		t.Fatalf("restored pages = %d", n)
	}
	if n := count(t, m2, pipeline.InstanceFile(), `SELECT count(*) FROM org_registry WHERE status = 'trashed'`); n != 1 {
		t.Fatalf("restored trashed orgs = %d", n)
	}
}

func TestBackupOfflineMatchesOnline(t *testing.T) {
	e := newBackupEnv(t)
	e.populate()
	online := mustBackup(t, e.dir, t.TempDir())
	if err := e.m.Close(); err != nil {
		t.Fatal(err)
	}
	offline := mustBackup(t, e.dir, t.TempDir())
	if a, b := tableHashes(t, online), tableHashes(t, offline); !reflect.DeepEqual(a, b) {
		t.Fatalf("online %v\noffline %v", a, b)
	}
	m1, _ := ReadManifest(online)
	m2, _ := ReadManifest(offline)
	if len(m1.Files) != len(m2.Files) {
		t.Fatalf("online %d files, offline %d", len(m1.Files), len(m2.Files))
	}
	for i := range m1.Files {
		if m1.Files[i].Path != m2.Files[i].Path {
			t.Fatalf("file %d: %s vs %s", i, m1.Files[i].Path, m2.Files[i].Path)
		}
	}
}

// A backup taken while writes keep arriving through the pipeline restores
// to a consistent state: every file passes integrity_check, and every org
// in the restored registry has its file and no other org file is present.
func TestBackupWhileWriting(t *testing.T) {
	e := newBackupEnv(t)
	a := e.createOrg("Busy")
	var (
		stop    atomic.Bool
		wg      sync.WaitGroup
		pages   atomic.Int64
		created atomic.Int64
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; !stop.Load(); i++ {
			if i%10 == 9 {
				if _, err := e.run(org.CmdCreateOrg, map[string]any{"orgId": uuid.NewV7().String(), "name": "Org " + uuid.NewV7().String()}); err == nil {
					created.Add(1)
				}
				continue
			}
			if _, err := e.run(kb.CmdCreatePage, map[string]any{"orgId": a.id, "pageId": uuid.NewV7().String(), "folderId": a.home,
				"name": "P" + uuid.NewV7().String()}); err != nil {
				t.Error(err)
				return
			}
			pages.Add(1)
		}
	}()
	waitFor(t, func() bool { return pages.Load() > 20 }, "writes before the backup")
	set := mustBackup(t, e.dir, t.TempDir())
	stop.Store(true)
	wg.Wait()

	dst := t.TempDir()
	if err := Restore(context.Background(), set, dst); err != nil {
		t.Fatal(err)
	}
	counts := tableCounts(t, dst) // runs integrity_check on every file
	n := counts["orgs/"+a.id+".db"]["page"]
	if n == 0 || int64(n) > pages.Load() {
		t.Fatalf("restored %d pages of %d written", n, pages.Load())
	}
	m2, err := Open(context.Background(), dst, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	moved, err := m2.QuarantineOrphans(context.Background())
	if err != nil || len(moved) != 0 {
		t.Fatalf("restored org files without a registry row: %v, %v", moved, err)
	}
	if reg := count(t, m2, pipeline.InstanceFile(), `SELECT count(*) FROM org_registry`); reg != len(counts)-1 {
		t.Fatalf("registry has %d orgs, set has %d org files", reg, len(counts)-1)
	}
	t.Logf("pages restored %d of %d, orgs created during the run %d", n, pages.Load(), created.Load())
}

func TestBackupFailureLeavesNoPartialSet(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no read-only folder permission bits: chmod 0500 leaves it writable")
	}
	e := newBackupEnv(t)
	o := e.createOrg("Acme")

	ro := t.TempDir()
	if err := os.Chmod(ro, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(ro, 0o700) })
	if _, err := Backup(context.Background(), e.dir, ro, "v", time.Now()); err == nil {
		t.Fatal("backup into a read-only folder succeeded")
	}
	if got := entriesOf(t, ro); len(got) != 0 {
		t.Fatalf("left %q", got)
	}

	// --out inside the data folder is refused before anything is created.
	inside := filepath.Join(e.dir, "backups")
	if _, err := Backup(context.Background(), e.dir, inside, "v", time.Now()); err == nil ||
		!strings.Contains(err.Error(), "inside the data folder") {
		t.Fatalf("backup into the data folder: %v", err)
	}
	if _, err := os.Lstat(inside); err == nil {
		t.Fatal("refused backup created its --out folder in the data folder")
	}
	if _, err := Backup(context.Background(), e.dir, e.dir, "v", time.Now()); err == nil {
		t.Fatal("backup into the data folder itself succeeded")
	}

	if _, err := Backup(context.Background(), t.TempDir(), t.TempDir(), "v", time.Now()); err == nil ||
		!strings.Contains(err.Error(), "instance.db") {
		t.Fatalf("backup of a folder without instance.db: %v", err)
	}

	// A snapshot that fails (the org file is not SQLite) removes the set.
	if err := e.m.Close(); err != nil {
		t.Fatal(err)
	}
	orgFile := filepath.Join(e.dir, "orgs", o.id+".db")
	_ = os.Remove(orgFile + "-wal")
	_ = os.Remove(orgFile + "-shm")
	if err := os.WriteFile(orgFile, []byte(strings.Repeat("not a database ", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	_, err := Backup(context.Background(), e.dir, out, "v", time.Now())
	if err == nil || !strings.Contains(err.Error(), "orgs/"+o.id+".db") {
		t.Fatalf("backup of a broken org file: %v", err)
	}
	if got := entriesOf(t, out); len(got) != 0 {
		t.Fatalf("left %q", got)
	}

	// A registry org whose file is missing fails too.
	if err := os.Remove(orgFile); err != nil {
		t.Fatal(err)
	}
	if _, err := Backup(context.Background(), e.dir, out, "v", time.Now()); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("backup with a missing org file: %v", err)
	}
	if got := entriesOf(t, out); len(got) != 0 {
		t.Fatalf("left %q", got)
	}
}

func TestBackupSyncsDirectories(t *testing.T) {
	e := newBackupEnv(t)
	orgID := e.attachedOrg("Acme").id
	if err := os.MkdirAll(filepath.Join(e.dir, "certs", "keys", "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	realSync := syncBackupDir
	t.Cleanup(func() { syncBackupDir = realSync })
	now := time.Now().UTC()
	setName := now.Format(SetNameLayout)
	setDirs := []string{"", "certs", "certs/keys", "certs/keys/empty", "orgs", "orgs/" + orgID, "orgs/" + orgID + "/files", "pages", "pages/Acme", "pages/Acme/Acme"}
	for _, output := range []string{".", "new/backups"} {
		t.Run(output, func(t *testing.T) {
			root := t.TempDir()
			parent := filepath.Join(root, output)
			set := filepath.Join(parent, setName)
			seen := map[string]bool{}
			syncBackupDir = func(dir string) error {
				if seen[dir] || seen[filepath.Dir(dir)] {
					t.Errorf("duplicate or out-of-order sync of %s after %v", dir, seen)
				}
				if _, err := os.Stat(filepath.Join(set, ManifestName)); err != nil {
					t.Errorf("sync before manifest: %v", err)
				}
				seen[dir] = true
				return realSync(dir)
			}
			if got, err := Backup(t.Context(), e.dir, parent, "v", now); err != nil || got.Path != set {
				t.Fatalf("backup = %q, %v", got.Path, err)
			}
			want := map[string]bool{root: true, parent: true}
			if parent != root {
				want[filepath.Dir(parent)] = true
			}
			for _, rel := range setDirs {
				want[filepath.Join(set, rel)] = true
			}
			if !reflect.DeepEqual(seen, want) {
				t.Errorf("synced %v, want %v", seen, want)
			}
		})
	}
}

func TestBackupSyncFailureRemovesSet(t *testing.T) {
	e := newBackupEnv(t)
	orgID := e.attachedOrg("Acme").id
	realSync := syncBackupDir
	t.Cleanup(func() { syncBackupDir = realSync })
	now := time.Now().UTC()
	name := now.Format(SetNameLayout)
	failed := errors.New("directory flush failed")
	for _, rel := range []string{"orgs/" + orgID + "/files", ".", "..", "../..", "../../.."} {
		t.Run(rel, func(t *testing.T) {
			parent := filepath.Join(t.TempDir(), "new", "backups")
			set := filepath.Join(parent, name)
			target := filepath.Join(set, rel)
			syncBackupDir = func(dir string) error {
				if dir == target {
					return failed
				}
				return realSync(dir)
			}
			got, err := Backup(t.Context(), e.dir, parent, "v", now)
			if got.Path != "" || !errors.Is(err, failed) || !strings.Contains(err.Error(), target) {
				t.Fatalf("sync failure at %s: backup = %q, %v", target, got.Path, err)
			}
			if _, err := os.Stat(set); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("partial set %s: %v", set, err)
			}
		})
	}
}

// Two backups in the same second name the same folder: the second fails and
// leaves the first one's set alone.
func TestBackupKeepsAnExistingSet(t *testing.T) {
	e := newBackupEnv(t)
	e.createOrg("Acme")
	out, now := t.TempDir(), time.Now()
	set, err := Backup(t.Context(), e.dir, out, "v", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Backup(t.Context(), e.dir, out, "v", now); err == nil {
		t.Fatal("a second backup took the first one's folder")
	}
	if err := Restore(t.Context(), set.Path, t.TempDir()); err != nil {
		t.Fatalf("the first set after the second backup: %v", err)
	}
}

// The hourly cleanup may delete an expired file and its blob between an
// org's snapshot and the copy of its blobs (AD-20): the backup leaves that
// file out (its row too, so the set restores consistent) instead of
// failing. A blob a live row still names that is missing still fails.
func TestBackupSkipsBlobsTheCleanupDeleted(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	page := uuid.NewV7().String()
	e.must(kb.CmdCreatePage, map[string]any{"orgId": o.id, "pageId": page, "folderId": o.home, "name": "Spec"})
	expired, expiredSHA := e.upload(o.id, page, "old.bin", "expired bytes")
	kept, keptSHA := e.upload(o.id, page, "kept.bin", "kept bytes")
	e.must(kb.CmdUpdatePageContent, map[string]any{"orgId": o.id, "pageId": page, "baseContentRevision": 1,
		"markdown": "![kept](nucleus://file/" + kept.ID + ")\n"})
	start := time.Now()
	if _, err := e.m.CleanupFiles(context.Background(), start, time.Hour); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { afterOrgSnapshot = nil })
	afterOrgSnapshot = func(string) {
		if n, err := e.m.CleanupFiles(context.Background(), start.Add(2*time.Hour), time.Hour); err != nil || n != 2 {
			t.Errorf("cleanup deleted %d (want the row and its blob): %v", n, err)
		}
	}
	set := mustBackup(t, e.dir, t.TempDir())
	afterOrgSnapshot = nil

	man, err := ReadManifest(set)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, f := range man.Files {
		paths = append(paths, f.Path)
	}
	if !slicesContains(paths, "orgs/"+o.id+"/files/"+keptSHA) || slicesContains(paths, "orgs/"+o.id+"/files/"+expiredSHA) {
		t.Fatalf("set files = %q", paths)
	}
	for _, side := range []string{"-journal", "-wal", "-shm"} {
		if _, err := os.Lstat(filepath.Join(set, "orgs", o.id+".db"+side)); err == nil {
			t.Fatalf("the snapshot left a %s file", side)
		}
	}
	dst := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := Restore(context.Background(), set, dst); err != nil {
		t.Fatal(err)
	}
	m2, err := Open(context.Background(), dst, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	if n := count(t, m2, pipeline.OrgFile(o.id), `SELECT count(*) FROM file WHERE file_id = '`+expired.ID+`'`); n != 0 {
		t.Fatal("the restored org names the left-out file")
	}
	if n := count(t, m2, pipeline.OrgFile(o.id), `SELECT count(*) FROM file WHERE file_id = '`+kept.ID+`'`); n != 1 {
		t.Fatal("the restored org lost the kept file")
	}

	// A missing blob a live row still names fails the backup.
	if err := os.Remove(filepath.Join(e.dir, "orgs", o.id, "files", keptSHA)); err != nil {
		t.Fatal(err)
	}
	if _, err := Backup(context.Background(), e.dir, t.TempDir(), "v", time.Now()); err == nil ||
		!strings.Contains(err.Error(), "its blob "+keptSHA+" is missing") {
		t.Fatalf("backup with a named blob missing: %v", err)
	}
}

func slicesContains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// A backup can enter an empty destination before the restoring process has
// created its marker. Seeing the new instance file must not authorize a read.
func TestBackupOverlapsRestore(t *testing.T) {
	e := newBackupEnv(t)
	e.createOrg("Acme")
	set := mustBackup(t, e.dir, t.TempDir())
	dst, out := t.TempDir(), t.TempDir()
	t.Cleanup(func() { beforeBackupInstanceStat = nil })
	beforeBackupInstanceStat = func() {
		ctx := interruptCopy{t.Context(), filepath.Join(dst, "instance.db")}
		if err := Restore(ctx, set, dst); !errors.Is(err, context.Canceled) {
			t.Fatalf("restore: %v", err)
		}
	}
	if _, err := Backup(t.Context(), dst, out, "test", time.Now()); err == nil || !strings.Contains(err.Error(), restoring) {
		t.Fatalf("overlapping backup did not reject the marker: %v", err)
	}
	if got := entriesOf(t, out); len(got) != 0 {
		t.Fatalf("backup left %q", got)
	}
}

// Active and trashed organizations keep their referenced attachments through
// a backup and a restore, wherever their files are; a missing or corrupt blob
// of either fails the backup and names the file (AD-2, AD-21).
func TestBackupAttachmentsOfActiveAndTrashedOrgs(t *testing.T) {
	te := newTrashEnv(t)
	e := &backupEnv{t: t, dir: te.m.Dir(), m: te.m, d: te.d, root: te.root}
	active, trashed, moved := e.attachedOrg("Active"), e.attachedOrg("Trashed"), e.attachedOrg("Moved")
	e.must(org.CmdTrashOrg, map[string]any{"orgId": trashed.id})
	// Trashed in the registry, but its file has not moved yet.
	inst, err := e.m.acquire(t.Context(), pipeline.InstanceFile(), false)
	if err != nil {
		t.Fatal(err)
	}
	_, err = inst.writer.Exec(`UPDATE org_registry SET status = 'trashed' WHERE org_id = ?`, moved.id)
	e.m.release(inst)
	if err != nil {
		t.Fatal(err)
	}
	live := map[string]string{
		active.id:  active.filesDir(e.dir, "active"),
		trashed.id: trashed.filesDir(e.dir, "trashed"),
		moved.id:   moved.filesDir(e.dir, "active"),
	}
	stray := strings.Repeat("a", 64)
	for _, dir := range live {
		if err := os.WriteFile(filepath.Join(dir, stray), []byte("unreferenced"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	set := mustBackup(t, e.dir, t.TempDir())
	checkSetOrgFiles(t, set, active, trashed, moved)
	checkAttachmentsRestore(t, set, e.root, active, trashed, moved)
	for _, o := range []attachedOrg{active, trashed} {
		checkBrokenBlobFails(t, e, o, filepath.Join(live[o.id], o.sha))
	}
	mustBackup(t, e.dir, t.TempDir())
}

// checkSetOrgFiles checks that the set holds exactly these orgs, each with
// its attachment.
func checkSetOrgFiles(t *testing.T, set string, orgs ...attachedOrg) {
	t.Helper()
	man, err := ReadManifest(set)
	if err != nil {
		t.Fatal(err)
	}
	var got, want []string
	for _, f := range man.Files {
		if strings.HasPrefix(f.Path, "orgs/") {
			got = append(got, f.Path)
		}
	}
	for _, o := range orgs {
		want = append(want, "orgs/"+o.id+".db", "orgs/"+o.id+"/files/"+o.sha)
	}
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("set files = %q\nwant %q", got, want)
	}
}

// checkAttachmentsRestore restores the set and checks that every attachment
// comes back, for a trashed org also after it leaves the trash.
func checkAttachmentsRestore(t *testing.T, set string, root access.Actor, active, trashed, moved attachedOrg) {
	t.Helper()
	dst := t.TempDir()
	if err := Restore(t.Context(), set, dst); err != nil {
		t.Fatal(err)
	}
	m2, err := Open(t.Context(), dst, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	if _, err := m2.ReconcileTrash(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		o      attachedOrg
		status string
		body   string
	}{{active, "active", "Active bytes"}, {trashed, "trashed", "Trashed bytes"}, {moved, "trashed", "Moved bytes"}} {
		if _, err := os.Stat(OrgFilePath(dst, c.o.id, c.status)); err != nil {
			t.Errorf("restored %s org file: %v", c.status, err)
		}
		if b, err := os.ReadFile(filepath.Join(c.o.filesDir(dst, c.status), c.o.sha)); err != nil || string(b) != c.body {
			t.Errorf("restored %s org attachment = %q, %v", c.status, b, err)
		}
	}
	// The trashed organization comes back whole.
	d2 := pipeline.New(m2, pipeline.Hooks{Auditor: AuditHook{}, Versions: history.Versions{}, Committed: pipeline.Committers{NewTrashFiles(m2, nil)}}, nil)
	e2 := &backupEnv{t: t, dir: dst, m: m2, d: d2, root: root}
	e2.must(org.CmdRestoreOrg, map[string]any{"orgId": trashed.id})
	if b, err := os.ReadFile(filepath.Join(trashed.filesDir(dst, "active"), trashed.sha)); err != nil || string(b) != "Trashed bytes" {
		t.Errorf("attachment after restoring the org from the trash = %q, %v", b, err)
	}
	if n := count(t, m2, pipeline.OrgFile(trashed.id), `SELECT count(*) FROM file`); n != 1 {
		t.Errorf("file rows after restoring the org = %d", n)
	}
}

// checkBrokenBlobFails checks that a backup fails, naming the org and the
// file, while the org's blob is corrupt or missing. It puts the blob back.
func checkBrokenBlobFails(t *testing.T, e *backupEnv, o attachedOrg, blob string) {
	t.Helper()
	good, err := os.ReadFile(blob)
	if err != nil {
		t.Fatal(err)
	}
	fails := func(reason string) {
		t.Helper()
		out := t.TempDir()
		_, err := Backup(t.Context(), e.dir, out, "v-test", time.Now())
		if err == nil || !strings.Contains(err.Error(), o.id) || !strings.Contains(err.Error(), o.file.ID) || !strings.Contains(err.Error(), reason) {
			t.Errorf("backup: %v; want it to name the org, the file and %q", err, reason)
		}
		if left := entriesOf(t, out); len(left) != 0 {
			t.Errorf("a failed backup left %q", left)
		}
	}
	if err := os.WriteFile(blob, []byte("corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	fails("content does not match its SHA-256")
	if err := os.Remove(blob); err != nil {
		t.Fatal(err)
	}
	fails("is missing")
	if err := os.WriteFile(blob, good, 0o600); err != nil {
		t.Fatal(err)
	}
}
