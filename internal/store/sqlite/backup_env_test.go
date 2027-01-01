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
	"runtime"
	"sort"
	"strings"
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
		tables, err := queryRows(t.Context(), db, scanText, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`)
		if err != nil {
			t.Fatal(err)
		}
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
			lines, err := queryRows(t.Context(), db, scanLine, `SELECT * FROM "`+tb+`"`)
			if err != nil {
				t.Fatal(err)
			}
			sort.Strings(lines)
			sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
			out[rel][tb] = hex.EncodeToString(sum[:])
		}
		_ = db.Close()
	}
	return out
}

// scanLine scans a row of any table into one line that shows every value.
func scanLine(row scanner) (string, error) {
	cols, err := row.(*sql.Rows).Columns()
	if err != nil {
		return "", err
	}
	vals, ptrs := make([]any, len(cols)), make([]any, len(cols))
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	err = row.Scan(ptrs...)
	return fmt.Sprintf("%#v", vals), err
}

func mustBackup(t *testing.T, dataDir, out string) string {
	t.Helper()
	set, err := Backup(context.Background(), dataDir, out, "v-test", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return set.Path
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

// attachedOrg is an org with one page and one file on it.
type attachedOrg struct {
	fixtureOrg
	file files.Info
	sha  string
}

func (e *backupEnv) attachedOrg(name string) attachedOrg {
	e.t.Helper()
	o := e.createOrg(name)
	page := uuid.NewV7().String()
	e.must(kb.CmdCreatePage, map[string]any{"orgId": o.id, "pageId": page, "folderId": o.home, "name": "Spec"})
	info, sha := e.upload(o.id, page, name+".bin", name+" bytes")
	return attachedOrg{o, info, sha}
}

// filesDir is where the org's blobs are under root, given where its registry
// status puts them.
func (o attachedOrg) filesDir(root, status string) string {
	return filepath.Join(filepath.Dir(OrgFilePath(root, o.id, status)), o.id, "files")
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
