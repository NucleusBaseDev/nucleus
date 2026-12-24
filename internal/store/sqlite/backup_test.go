package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

// backupEnv is a data folder served by a real Manager and pipeline.
type backupEnv struct {
	t    *testing.T
	dir  string
	m    *Manager
	d    *pipeline.Dispatcher
	root access.Actor
	// blob is the sha256 of the file populate uploads.
	blob string
}

func newBackupEnv(t *testing.T) *backupEnv {
	t.Helper()
	return newBackupEnvIn(t, t.TempDir())
}

func newBackupEnvIn(t *testing.T, dir string) *backupEnv {
	t.Helper()
	m, err := Open(context.Background(), dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	d := pipeline.New(m, pipeline.Hooks{Auditor: AuditHook{}, Versions: history.Versions{}}, nil)
	return &backupEnv{t: t, dir: dir, m: m, d: d, root: access.RootActor(org.RootUserID)}
}

func (e *backupEnv) run(name string, payload map[string]any) (json.RawMessage, error) {
	b, _ := json.Marshal(payload)
	return e.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: name, Payload: b, Actor: e.root})
}

func (e *backupEnv) must(name string, payload map[string]any) json.RawMessage {
	e.t.Helper()
	raw, err := e.run(name, payload)
	if err != nil {
		e.t.Fatalf("%s: %v", name, err)
	}
	return raw
}

type fixtureOrg struct{ id, ws, home string }

// upload stores body as a file of the page through the one upload path,
// and returns it with its blob's sha256.
func (e *backupEnv) upload(orgID, pageID, name, body string) (files.Info, string) {
	e.t.Helper()
	fs := NewFilesStore(e.m)
	u := files.NewUploader(fs, fs, settings.NewCascadeReader(NewSettingsStore(e.m)))
	info, err := u.Upload(context.Background(), e.d, e.root, orgID, files.Item{Kind: files.KindPage, ID: pageID}, name, "", int64(len(body)), strings.NewReader(body))
	if err != nil {
		e.t.Fatalf("upload %s: %v", name, err)
	}
	sum := sha256.Sum256([]byte(body))
	return info, hex.EncodeToString(sum[:])
}

func (e *backupEnv) createOrg(name string) fixtureOrg {
	e.t.Helper()
	id := uuid.NewV7().String()
	var res org.CreateOrgResult
	_ = json.Unmarshal(e.must(org.CmdCreateOrg, map[string]any{"orgId": id, "name": name}), &res)
	return fixtureOrg{id: id, ws: res.Workspaces[0].ID, home: res.Workspaces[0].HomeFolderID}
}

// populate writes users' tokens, orgs (one trashed), pages, issues,
// versions, an uploaded file, certificates and the files a backup leaves
// out (among them blobs no file row names).
func (e *backupEnv) populate() (active, trashed fixtureOrg) {
	e.t.Helper()
	active, trashed = e.createOrg("Acme"), e.createOrg("Old")
	for _, o := range []fixtureOrg{active, trashed} {
		page := uuid.NewV7().String()
		e.must(kb.CmdCreatePage, map[string]any{"orgId": o.id, "pageId": page, "folderId": o.home, "name": "Spec"})
		if o == active {
			_, e.blob = e.upload(o.id, page, "attachment.bin", "attachment bytes")
		}
		e.must(history.CmdSaveVersion, map[string]any{"orgId": o.id, "itemKind": "page", "itemId": page})
		var pr issues.ProjectResult
		_ = json.Unmarshal(e.must(issues.CmdCreateProject, map[string]any{"orgId": o.id, "projectId": uuid.NewV7().String(),
			"workspaceId": o.ws, "name": "Board", "keyPrefix": "BAK"}), &pr)
		e.must(issues.CmdCreateIssue, map[string]any{"orgId": o.id, "issueId": uuid.NewV7().String(), "projectId": pr.ID, "title": "T"})
	}
	_, hash, hint, err := org.NewTokenSecret()
	if err != nil {
		e.t.Fatal(err)
	}
	e.must(org.CmdCreateAccessToken, map[string]any{"tokenId": uuid.NewV7().String(), "name": "laptop", "tokenHash": hash, "prefixHint": hint})
	// Trash state is stamped directly: org trash has no command yet.
	f, err := e.m.acquire(context.Background(), pipeline.InstanceFile(), false)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := f.writer.Exec(`UPDATE org_registry SET status = 'trashed' WHERE org_id = ?`, trashed.id); err != nil {
		e.t.Fatal(err)
	}
	e.m.release(f)

	write := func(rel, body string) {
		p := filepath.Join(e.dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			e.t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			e.t.Fatal(err)
		}
	}
	write("orgs/"+active.id+"/files/ab/stray.bin", "not named by a file row")
	write("certs/acme_account+key", "account key")
	write("certs/nucleus.example.com", "cert and key")
	write("quarantine/x/orphan.db", "not taken")
	write("orgs/"+active.id+"/files/notes-wal", "not named by a file row either")
	write(".lock", "1\n")
	return active, trashed
}

// tableCounts is the row count of every table in each SQLite file of dir.
func tableCounts(t *testing.T, dir string) map[string]map[string]int {
	t.Helper()
	files := []string{"instance.db"}
	matches, _ := filepath.Glob(filepath.Join(dir, "orgs", "*.db"))
	for _, m := range matches {
		files = append(files, "orgs/"+filepath.Base(m))
	}
	out := map[string]map[string]int{}
	for _, rel := range files {
		db, err := openReadOnly(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		var check string
		if err := db.QueryRow("PRAGMA integrity_check").Scan(&check); err != nil || check != "ok" {
			t.Fatalf("%s integrity_check = %q, %v", rel, check, err)
		}
		rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
		if err != nil {
			t.Fatal(err)
		}
		var tables []string
		for rows.Next() {
			var n string
			_ = rows.Scan(&n)
			tables = append(tables, n)
		}
		rows.Close()
		out[rel] = map[string]int{}
		for _, tb := range tables {
			var n int
			if err := db.QueryRow(`SELECT count(*) FROM "` + tb + `"`).Scan(&n); err != nil {
				t.Fatal(err)
			}
			out[rel][tb] = n
		}
		_ = db.Close()
	}
	return out
}

// tableHashes is, for every table in each SQLite file of dir, a SHA-256 of
// all its rows (each row's values formatted, rows sorted), so two folders
// compare equal only when every column value matches.
func tableHashes(t *testing.T, dir string) map[string]map[string]string {
	t.Helper()
	out := map[string]map[string]string{}
	for rel, tables := range tableCounts(t, dir) {
		db, err := openReadOnly(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		out[rel] = map[string]string{}
		for tb := range tables {
			rows, err := db.Query(`SELECT * FROM "` + tb + `"`)
			if err != nil {
				t.Fatal(err)
			}
			cols, _ := rows.Columns()
			var lines []string
			for rows.Next() {
				vals := make([]any, len(cols))
				ptrs := make([]any, len(cols))
				for i := range vals {
					ptrs[i] = &vals[i]
				}
				if err := rows.Scan(ptrs...); err != nil {
					t.Fatal(err)
				}
				lines = append(lines, fmt.Sprintf("%#v", vals))
			}
			rows.Close()
			sort.Strings(lines)
			sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
			out[rel][tb] = hex.EncodeToString(sum[:])
		}
		_ = db.Close()
	}
	return out
}

func mustBackup(t *testing.T, dataDir, out string) string {
	t.Helper()
	set, err := Backup(context.Background(), dataDir, out, "v-test", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func checkModes(t *testing.T, root string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return // Windows has no Unix permission bits to check
	}
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		st, _ := d.Info()
		want := os.FileMode(0o600)
		if d.IsDir() {
			want = 0o700
		}
		if p == root && d.IsDir() {
			// The data folder itself is the caller's.
			return nil
		}
		if st.Mode().Perm() != want {
			t.Errorf("%s mode %v, want %v", p, st.Mode().Perm(), want)
		}
		return nil
	})
}

func TestBackupAndRestoreRoundTrip(t *testing.T) {
	e := newBackupEnv(t)
	active, trashed := e.populate()
	set := mustBackup(t, e.dir, t.TempDir())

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
	want := []string{
		"certs/acme_account+key", "certs/nucleus.example.com", "instance.db",
		"orgs/" + active.id + "/files/" + e.blob, "orgs/" + active.id + ".db", "orgs/" + trashed.id + ".db",
	}
	sort.Strings(want)
	if !reflect.DeepEqual(paths, want) {
		t.Fatalf("set files = %q\nwant %q", paths, want)
	}
	if man.ManifestVersion != 1 || man.Version != "v-test" || man.CreatedAt == "" {
		t.Fatalf("manifest = %+v", man)
	}

	before := tableCounts(t, e.dir)
	if before["instance.db"]["access_token"] != 1 || before["orgs/"+active.id+".db"]["version"] == 0 {
		t.Fatalf("fixture counts = %v", before)
	}
	dst := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, ".lock"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Restore(context.Background(), set, dst); err != nil {
		t.Fatal(err)
	}
	checkModes(t, dst)
	if after := tableCounts(t, dst); !reflect.DeepEqual(before, after) {
		t.Fatalf("restored counts differ:\nbefore %v\nafter  %v", before, after)
	}
	a, bHashes := tableHashes(t, e.dir), tableHashes(t, dst)
	delete(a["instance.db"], "data_epoch")
	delete(bHashes["instance.db"], "data_epoch")
	if b := bHashes; !reflect.DeepEqual(a, b) {
		t.Fatalf("restored content differs:\nlive     %v\nrestored %v", a, b)
	}
	b, err := os.ReadFile(filepath.Join(dst, "orgs", active.id, "files", e.blob))
	if err != nil || string(b) != "attachment bytes" {
		t.Fatalf("attachment = %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(dst, "orgs", trashed.id, "files")); err != nil {
		t.Fatalf("trashed org files/ folder: %v", err)
	}

	// The restored folder serves: it opens, migrates nothing new and reads.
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

func entriesOf(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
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

// rewriteManifest recomputes a set file's size and SHA-256 after a test
// changed it, so only the check under test fails.
func rewriteManifest(t *testing.T, set string, edit func(*Manifest)) {
	t.Helper()
	man, err := ReadManifest(set)
	if err != nil {
		t.Fatal(err)
	}
	for i := range man.Files {
		man.Files[i].Size, man.Files[i].SHA256, _ = hashFile(filepath.Join(set, filepath.FromSlash(man.Files[i].Path)))
	}
	if edit != nil {
		edit(&man)
	}
	b, _ := json.Marshal(man)
	if err := os.WriteFile(filepath.Join(set, ManifestName), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRestoreRefusals(t *testing.T) {
	e := newBackupEnv(t)
	o := e.createOrg("Acme")
	page := uuid.NewV7().String()
	e.must(kb.CmdCreatePage, map[string]any{"orgId": o.id, "pageId": page, "folderId": o.home, "name": "Spec"})
	_, blob := e.upload(o.id, page, "a.txt", "hello")
	fresh := func() string { return mustBackup(t, e.dir, t.TempDir()) }
	restore := func(set string) (string, error) {
		dst := t.TempDir()
		err := Restore(context.Background(), set, dst)
		if err != nil {
			if got := entriesOf(t, dst); len(got) != 0 {
				t.Errorf("refused restore left %q", got)
			}
		}
		return dst, err
	}

	t.Run("legacy manifest", func(t *testing.T) {
		set := fresh()
		rewriteManifest(t, set, func(m *Manifest) { m.ManifestVersion = 0 })
		if _, err := restore(set); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("future manifest", func(t *testing.T) {
		set := fresh()
		rewriteManifest(t, set, func(m *Manifest) { m.ManifestVersion = 2 })
		if _, err := restore(set); err == nil {
			t.Fatal("accepted future manifest")
		}
	})
	for name, edit := range map[string]func(*Manifest){
		"missing binary version": func(m *Manifest) { m.Version = "" },
		"invalid creation time":  func(m *Manifest) { m.CreatedAt = "yesterday" },
	} {
		t.Run(name, func(t *testing.T) {
			set := fresh()
			rewriteManifest(t, set, edit)
			if _, err := restore(set); err == nil {
				t.Fatal("accepted invalid manifest metadata")
			}
		})
	}
	for _, rel := range []string{"orgs/" + o.id + ".db", "orgs/" + o.id + "/files/" + blob} {
		t.Run("omitted "+rel, func(t *testing.T) {
			set := fresh()
			rewriteManifest(t, set, func(m *Manifest) {
				for i, f := range m.Files {
					if f.Path == rel {
						m.Files = append(m.Files[:i], m.Files[i+1:]...)
						break
					}
				}
			})
			if err := os.Remove(filepath.Join(set, rel)); err != nil {
				t.Fatal(err)
			}
			if _, err := restore(set); err == nil {
				t.Fatal("accepted incomplete set")
			}
		})
	}
	t.Run("used folder", func(t *testing.T) {
		set := fresh()
		err := Restore(context.Background(), set, e.dir)
		if err == nil || !strings.Contains(err.Error(), "restore into an empty folder") {
			t.Fatalf("restore into a used folder: %v", err)
		}
	})
	t.Run("tampered file", func(t *testing.T) {
		set := fresh()
		p := filepath.Join(set, "orgs", o.id, "files", blob)
		if err := os.WriteFile(p, []byte("HELLO"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := restore(set)
		if err == nil || !strings.Contains(err.Error(), "orgs/"+o.id+"/files/"+blob+" does not match the manifest") {
			t.Fatalf("tampered set: %v", err)
		}
	})
	t.Run("missing file", func(t *testing.T) {
		set := fresh()
		if err := os.Remove(filepath.Join(set, "orgs", o.id+".db")); err != nil {
			t.Fatal(err)
		}
		if _, err := restore(set); err == nil || !strings.Contains(err.Error(), "orgs/"+o.id+".db") {
			t.Fatalf("missing file: %v", err)
		}
	})
	t.Run("extra file", func(t *testing.T) {
		set := fresh()
		if err := os.WriteFile(filepath.Join(set, "certs-extra"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := restore(set); err == nil || !strings.Contains(err.Error(), "certs-extra is not in the manifest") {
			t.Fatalf("extra file: %v", err)
		}
	})
	t.Run("path outside the set", func(t *testing.T) {
		set := fresh()
		rewriteManifest(t, set, func(m *Manifest) {
			m.Files = append(m.Files, ManifestFile{Path: "../evil", Size: 1, SHA256: "x"})
		})
		if _, err := restore(set); err == nil || !strings.Contains(err.Error(), `unexpected file "../evil"`) {
			t.Fatalf("escaping path: %v", err)
		}
	})
	t.Run("newer schema", func(t *testing.T) {
		set := fresh()
		p := filepath.Join(set, "orgs", o.id+".db")
		w, err := openWritable(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Exec("PRAGMA user_version = 999"); err != nil {
			t.Fatal(err)
		}
		_ = w.Close()
		rewriteManifest(t, set, func(m *Manifest) {
			for i := range m.Files {
				if m.Files[i].Path == "orgs/"+o.id+".db" {
					v := 999
					m.Files[i].UserVersion = &v
				}
			}
		})
		ms, _ := migrations(pipeline.FileOrg)
		_, err = restore(set)
		want := "orgs/" + o.id + ".db schema version 999 is newer than this binary (" + itoa(len(ms)) + ")"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("newer schema: %v", err)
		}
	})
}

func openWritable(p string) (*sql.DB, error) {
	return sql.Open("sqlite", fileURI(p))
}

func itoa(n int) string { return strconv.Itoa(n) }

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

// Interrupt once the first file has been copied, before the next one starts.
type interruptCopy struct {
	context.Context
	first string
}

func (c interruptCopy) Err() error {
	if _, err := os.Stat(c.first); err == nil {
		return context.Canceled
	}
	return c.Context.Err()
}

func TestRestoreInterrupted(t *testing.T) {
	e := newBackupEnv(t)
	e.createOrg("Acme")
	set := mustBackup(t, e.dir, t.TempDir())
	dst := t.TempDir()
	ctx := interruptCopy{t.Context(), filepath.Join(dst, "instance.db")}
	if err := Restore(ctx, set, dst); err != context.Canceled {
		t.Fatalf("restore: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, restoring)); err != nil {
		t.Fatal(err)
	}
	if m, err := Open(t.Context(), dst, Options{}); err == nil {
		_ = m.Close()
		t.Fatal("opened partial data")
	}
	if _, err := Backup(t.Context(), dst, t.TempDir(), "test", time.Now()); err == nil {
		t.Fatal("backed up partial data")
	}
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
		if err := Restore(ctx, set, dst); err != context.Canceled {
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
// of either fails the backup and names the file (BEN-73, AD-2, AD-21).
func TestBackupAttachmentsOfActiveAndTrashedOrgs(t *testing.T) {
	te := newTrashEnv(t)
	e := &backupEnv{t: t, dir: te.m.Dir(), m: te.m, d: te.d, root: te.root}
	type attached struct {
		fixtureOrg
		file files.Info
		sha  string
	}
	add := func(name string) attached {
		o := e.createOrg(name)
		page := uuid.NewV7().String()
		e.must(kb.CmdCreatePage, map[string]any{"orgId": o.id, "pageId": page, "folderId": o.home, "name": "Spec"})
		info, sha := e.upload(o.id, page, name+".bin", name+" bytes")
		return attached{o, info, sha}
	}
	active, trashed, moved := add("Active"), add("Trashed"), add("Moved")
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
	filesDir := func(root string, o attached, status string) string {
		return filepath.Join(filepath.Dir(OrgFilePath(root, o.id, status)), o.id, "files")
	}
	live := map[string]string{
		active.id:  filesDir(e.dir, active, "active"),
		trashed.id: filesDir(e.dir, trashed, "trashed"),
		moved.id:   filesDir(e.dir, moved, "active"),
	}
	stray := strings.Repeat("a", 64)
	for _, dir := range live {
		if err := os.WriteFile(filepath.Join(dir, stray), []byte("unreferenced"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	set := mustBackup(t, e.dir, t.TempDir())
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
	for _, o := range []attached{active, trashed, moved} {
		want = append(want, "orgs/"+o.id+".db", "orgs/"+o.id+"/files/"+o.sha)
	}
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("set files = %q\nwant %q", got, want)
	}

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
		o      attached
		status string
		body   string
	}{{active, "active", "Active bytes"}, {trashed, "trashed", "Trashed bytes"}, {moved, "trashed", "Moved bytes"}} {
		if _, err := os.Stat(OrgFilePath(dst, c.o.id, c.status)); err != nil {
			t.Errorf("restored %s org file: %v", c.status, err)
		}
		if b, err := os.ReadFile(filepath.Join(filesDir(dst, c.o, c.status), c.o.sha)); err != nil || string(b) != c.body {
			t.Errorf("restored %s org attachment = %q, %v", c.status, b, err)
		}
	}
	// The trashed organization comes back whole.
	d2 := pipeline.New(m2, pipeline.Hooks{Auditor: AuditHook{}, Versions: history.Versions{}, Committed: pipeline.Committers{NewTrashFiles(m2, nil)}}, nil)
	e2 := &backupEnv{t: t, dir: dst, m: m2, d: d2, root: e.root}
	e2.must(org.CmdRestoreOrg, map[string]any{"orgId": trashed.id})
	if b, err := os.ReadFile(filepath.Join(filesDir(dst, trashed, "active"), trashed.sha)); err != nil || string(b) != "Trashed bytes" {
		t.Errorf("attachment after restoring the org from the trash = %q, %v", b, err)
	}
	if n := count(t, m2, pipeline.OrgFile(trashed.id), `SELECT count(*) FROM file`); n != 1 {
		t.Errorf("file rows after restoring the org = %d", n)
	}

	for _, o := range []attached{active, trashed} {
		blob := filepath.Join(live[o.id], o.sha)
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
	mustBackup(t, e.dir, t.TempDir())
}
