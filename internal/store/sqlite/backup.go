package sqlite

// Backup sets and restore (AD-21, FR-83, FR-84). A set is one folder:
//
//	instance.db              online snapshot (VACUUM INTO)
//	orgs/<id>.db             online snapshot of every org in that snapshot's org_registry
//	orgs/<id>/files/<sha256> the blobs the org snapshot's file rows name,
//	                         each checked against its name
//	certs/...                copied
//	manifest.json            binary version, creation time, and each file's
//	                         path, size, SHA-256 and, for SQLite files, kind
//	                         and user_version
//
// Backup reads the live files only through read-only SQLite connections: it
// never takes data/.lock, never migrates and never writes a live file, so it
// runs the same whether serve is running or not. Restore writes into an
// empty data folder whose .lock the caller holds.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// afterOrgSnapshot, when set (tests only), runs between an org's snapshot
// and the copy of its blobs.
var afterOrgSnapshot func(orgID string)

// beforeBackupInstanceStat lets tests interleave a restore with the first
// observation of instance.db.
var beforeBackupInstanceStat func()

// ManifestName is the manifest file of a backup set.
const ManifestName = "manifest.json"

// SetNameLayout names a set folder by its UTC creation time.
const SetNameLayout = "2006-01-02_15-04-05"

// Manifest describes a backup set.
type Manifest struct {
	ManifestVersion int `json:"manifest_version,omitempty"`
	// Version is the version of the binary that wrote the set.
	Version   string         `json:"version"`
	CreatedAt string         `json:"created_at"`
	Files     []ManifestFile `json:"files"`
}

// ManifestFile is one file of a set. Path is slash-separated and relative
// to the set folder.
type ManifestFile struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	// Kind and UserVersion are set for SQLite files only.
	Kind        pipeline.FileKind `json:"kind,omitempty"`
	UserVersion *int              `json:"user_version,omitempty"`
}

// backupBusyTimeout bounds how long a snapshot waits on a lock held by serve.
const backupBusyTimeout = 5 * time.Second

// Backup writes a consistent backup set of dataDir into a new folder
// outParent/<YYYY-MM-DD_HH-MM-SS> (UTC, from now) and returns its path.
// Folders are 0700 and files 0600. On any failure the partial set is
// removed.
func Backup(ctx context.Context, dataDir, outParent, binaryVersion string, now time.Time) (_ string, err error) {
	src, err := filepath.Abs(dataDir)
	if err != nil {
		return "", err
	}
	instPath := filepath.Join(src, "instance.db")
	// Observe instance.db *before* checking the marker. Restore requires an
	// empty directory, so once the file exists a restore can only be one
	// already in progress. That restore keeps its marker until publication.
	if beforeBackupInstanceStat != nil {
		beforeBackupInstanceStat()
	}
	st, statErr := os.Stat(instPath)
	if err := checkRestore(src); err != nil {
		return "", err
	}
	if statErr != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("backup: %s has no instance.db; is it a Nucleus data folder?", src)
	}
	now = now.UTC()
	set, err := filepath.Abs(filepath.Join(outParent, now.Format(SetNameLayout)))
	if err != nil {
		return "", err
	}
	// Checked before anything is created: a refused --out leaves the data
	// folder untouched.
	if within(src, set) {
		return "", fmt.Errorf("backup: the set %s would be inside the data folder %s", set, src)
	}
	if err := private.MkdirAll(outParent, 0o700); err != nil {
		return "", fmt.Errorf("backup: %w", err)
	}
	if err := private.Mkdir(set, 0o700); err != nil {
		return "", fmt.Errorf("backup: %w", err)
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(set)
		}
	}()
	if err := private.Restrict(set, 0o700); err != nil {
		return "", err
	}

	// instance.db first; the orgs to take are the ones its snapshot lists,
	// so an org created after it is in neither.
	versions := map[string]int{}
	instOut := filepath.Join(set, "instance.db")
	if err := snapshot(ctx, instPath, instOut); err != nil {
		return "", fmt.Errorf("backup: instance.db: %w", err)
	}
	registry, uv, err := readSnapshot(ctx, instOut, true)
	if err != nil {
		return "", fmt.Errorf("backup: instance.db: %w", err)
	}
	versions["instance.db"] = uv
	if len(registry) > 0 {
		if err := private.Mkdir(filepath.Join(set, "orgs"), 0o700); err != nil {
			return "", err
		}
	}
	for _, row := range registry {
		id := row.id
		rel := "orgs/" + id + ".db"
		// A trashed organization's file is in trash/orgs/ (AD-28). The set
		// keeps it under orgs/: after a restore of the set, startup
		// reconciliation moves it back to the trash.
		live := OrgFilePath(src, row.id, row.status)
		// A registry commit and its file move can straddle the snapshot.
		if _, err := os.Stat(live); errors.Is(err, os.ErrNotExist) {
			other := "trashed"
			if row.status == "trashed" {
				other = "active"
			}
			live = OrgFilePath(src, row.id, other)
		}
		dir := filepath.Dir(live)
		if _, err := os.Stat(live); err != nil {
			return "", fmt.Errorf("backup: %s is in org_registry but its file is missing: %w", rel, err)
		}
		out := filepath.Join(set, "orgs", id+".db")
		if err := snapshot(ctx, live, out); err != nil {
			return "", fmt.Errorf("backup: %s: %w", rel, err)
		}
		if _, versions[rel], err = readSnapshot(ctx, out, false); err != nil {
			return "", fmt.Errorf("backup: %s: %w", rel, err)
		}
		if afterOrgSnapshot != nil {
			afterOrgSnapshot(id)
		}
		if err := copyBlobs(ctx, out, live, filepath.Join(dir, id, "files"), filepath.Join(set, "orgs", id, "files")); err != nil {
			return "", fmt.Errorf("backup: orgs/%s/files: %w", id, err)
		}
	}
	if err := copyTree(filepath.Join(src, "certs"), filepath.Join(set, "certs")); err != nil {
		return "", fmt.Errorf("backup: certs: %w", err)
	}

	man := Manifest{ManifestVersion: 1, Version: binaryVersion, CreatedAt: now.Format(time.RFC3339)}
	err = filepath.WalkDir(set, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(set, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		size, sum, err := hashFile(p)
		if err != nil {
			return err
		}
		f := ManifestFile{Path: rel, Size: size, SHA256: sum}
		if v, ok := versions[rel]; ok {
			f.Kind, f.UserVersion = sqliteKind(rel), &v
		}
		man.Files = append(man.Files, f)
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("backup: manifest: %w", err)
	}
	sort.Slice(man.Files, func(i, j int) bool { return man.Files[i].Path < man.Files[j].Path })
	// One field per line, unescaped: the helper scripts read it without a
	// JSON parser.
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(man); err != nil {
		return "", err
	}
	if err := writeFileSync(filepath.Join(set, ManifestName), b.Bytes()); err != nil {
		return "", fmt.Errorf("backup: manifest: %w", err)
	}
	return set, nil
}

// within reports whether p is dir or below it, comparing the absolute paths
// and, where they exist, the paths with symlinks resolved.
func within(dir, p string) bool {
	under := func(d, q string) bool {
		rel, err := filepath.Rel(d, q)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	if under(dir, p) {
		return true
	}
	rd, err := private.RealPath(dir)
	if err != nil {
		return false
	}
	// Resolve the longest existing ancestor of p.
	rest := ""
	for q := p; ; q = filepath.Dir(q) {
		if r, err := private.RealPath(q); err == nil {
			return under(rd, filepath.Join(r, rest))
		}
		if filepath.Dir(q) == q {
			return false
		}
		rest = filepath.Join(filepath.Base(q), rest)
	}
}

// snapshot writes a consistent copy of the SQLite file src to dst with
// VACUUM INTO on a read-only connection: it reads one snapshot, never
// migrates and never writes src.
func snapshot(ctx context.Context, src, dst string) error {
	db, err := openReadOnly(src)
	if err != nil {
		return err
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", dst); err != nil {
		return err
	}
	return private.Restrict(dst, 0o600)
}

// openReadOnly opens an existing SQLite file read-only, with no migration.
func openReadOnly(p string) (*sql.DB, error) {
	q := url.Values{}
	q.Set("mode", "ro")
	q.Add("_pragma", "synchronous(FULL)")
	q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", backupBusyTimeout.Milliseconds()))
	db, err := sql.Open("sqlite", fileURI(p)+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

// OrgFilePath maps an active or trashed registry row to its database.
func OrgFilePath(root, id, status string) string {
	if status == "trashed" {
		return filepath.Join(root, "trash", "orgs", id+".db")
	}
	return filepath.Join(root, "orgs", id+".db")
}

type snapshotOrg struct{ id, status string }

// readSnapshot checks a snapshot and returns its user_version and, for
// instance.db, the org ids in its org_registry (active and trashed).
func readSnapshot(ctx context.Context, p string, instance bool) (registry []snapshotOrg, userVersion int, err error) {
	db, err := openReadOnly(p)
	if err != nil {
		return nil, 0, err
	}
	defer db.Close()
	var ok string
	if err := db.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&ok); err != nil {
		return nil, 0, err
	}
	if ok != "ok" {
		return nil, 0, fmt.Errorf("snapshot fails quick_check: %s", ok)
	}
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&userVersion); err != nil {
		return nil, 0, err
	}
	if !instance {
		// Version 1 predates the organization row. Later snapshots must
		// represent the exact organization named by the registry.
		if userVersion >= 2 {
			var id string
			if err := db.QueryRowContext(ctx, "SELECT org_id FROM org").Scan(&id); err != nil {
				return nil, 0, err
			}
			if id+".db" != filepath.Base(p) {
				return nil, 0, fmt.Errorf("organization identity does not match file name")
			}
		}
		return nil, userVersion, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT org_id, status FROM org_registry WHERE status IN ('active', 'trashed') ORDER BY org_id`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, status string
		if err := rows.Scan(&id, &status); err != nil {
			return nil, 0, err
		}
		if !orgIDPattern.MatchString(id) {
			return nil, 0, fmt.Errorf("org_registry holds an invalid org id %q", id)
		}
		registry = append(registry, snapshotOrg{id, status})
	}
	return registry, userVersion, rows.Err()
}

// copyBlobs copies the blobs the org snapshot's `file` rows name (none
// when the snapshot predates the table) from src into dst, each checked
// against its sha256 name (AD-21). The hourly cleanup job may delete an
// expired row and its blob after the snapshot was taken (AD-20): a missing
// blob that no row of the live org file liveDB names any more is left out,
// and so are its rows, deleted from the snapshot, so the set holds the org
// as if the cleanup had run first. A blob still named that is missing (or
// changed) fails the backup, naming the file.
func copyBlobs(ctx context.Context, snapshotPath, liveDB, src, dst string) error {
	blobs, err := snapshotBlobs(ctx, snapshotPath)
	if err != nil || len(blobs) == 0 {
		return err
	}
	if err := private.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	var gone []string
	for _, b := range blobs {
		if !shaPattern.MatchString(b.sha) {
			return fmt.Errorf("file %s (%q) has a malformed sha256 %q", b.id, b.name, b.sha)
		}
		in, err := private.Open(filepath.Join(src, b.sha))
		if errors.Is(err, fs.ErrNotExist) {
			named, nerr := liveNamesBlob(ctx, liveDB, b.sha)
			if nerr != nil {
				return fmt.Errorf("file %s (%q): its blob %s is missing, and the live org file cannot be read: %w", b.id, b.name, b.sha, nerr)
			}
			if !named {
				gone = append(gone, b.sha)
				continue
			}
			// Still named: a new upload of the same bytes may have written
			// the blob again since.
			in, err = private.Open(filepath.Join(src, b.sha))
			if errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("file %s (%q): its blob %s is missing", b.id, b.name, b.sha)
			}
		}
		if err != nil {
			return err
		}
		_, err = copyFile(in, filepath.Join(dst, b.sha), b.sha)
		_ = in.Close()
		if err != nil {
			return fmt.Errorf("file %s (%q): blob %s: %w", b.id, b.name, b.sha, err)
		}
	}
	if len(gone) > 0 {
		if err := dropSnapshotFiles(ctx, snapshotPath, gone); err != nil {
			return fmt.Errorf("leaving out the files the cleanup deleted: %w", err)
		}
	}
	return nil
}

// snapshotBlob is one blob a snapshot's file rows name, with one of them.
type snapshotBlob struct{ sha, id, name string }

// snapshotBlobs lists the blobs the snapshot's file rows name.
func snapshotBlobs(ctx context.Context, snapshotPath string) ([]snapshotBlob, error) {
	db, err := openReadOnly(snapshotPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var n int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'file'`).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, nil
	}
	rows, err := db.QueryContext(ctx, `SELECT sha256, min(file_id), min(name) FROM file GROUP BY sha256 ORDER BY sha256`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var blobs []snapshotBlob
	for rows.Next() {
		var b snapshotBlob
		if err := rows.Scan(&b.sha, &b.id, &b.name); err != nil {
			return nil, err
		}
		blobs = append(blobs, b)
	}
	return blobs, rows.Err()
}

// liveNamesBlob reports whether a file row of the live org file names the
// blob, read on a read-only connection (Backup never writes a live file).
func liveNamesBlob(ctx context.Context, liveDB, sha string) (bool, error) {
	db, err := openReadOnly(liveDB)
	if err != nil {
		return false, err
	}
	defer db.Close()
	var named bool
	err = db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM file WHERE sha256 = ?)`, sha).Scan(&named)
	return named, err
}

// dropSnapshotFiles deletes the file rows naming shas from the set's own
// snapshot (never a live file), in rollback-journal mode so no side file
// is left beside it.
func dropSnapshotFiles(ctx context.Context, snapshotPath string, shas []string) error {
	q := url.Values{}
	q.Set("mode", "rw")
	q.Add("_pragma", "journal_mode(DELETE)")
	db, err := sql.Open("sqlite", fileURI(snapshotPath)+"?"+q.Encode())
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	err = func() error {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, sha := range shas {
			if _, err := tx.ExecContext(ctx, `DELETE FROM file WHERE sha256 = ?`, sha); err != nil {
				return err
			}
		}
		return tx.Commit()
	}()
	if cerr := db.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	for _, side := range []string{"-journal", "-wal", "-shm"} {
		if _, err := os.Lstat(snapshotPath + side); err == nil {
			return fmt.Errorf("the snapshot left %s behind", filepath.Base(snapshotPath+side))
		}
	}
	return private.Restrict(snapshotPath, 0o600)
}

// copyTree copies the regular files under src (an org's files/ or certs/)
// into dst (folders 0700, files 0600). A missing src copies nothing;
// symlinks and other special files are skipped, and so is a file that
// disappears during the copy (autocert renames temp files in certs/).
// Every name is copied: SQLite side files live only at the top level and in
// orgs/, which are never copied as folders.
func copyTree(src, dst string) error {
	if _, err := os.Lstat(src); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p != src && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		out := filepath.Join(dst, rel)
		switch {
		case d.IsDir():
			if err := private.MkdirAll(out, 0o700); err != nil {
				return err
			}
			return private.Restrict(out, 0o700)
		case !d.Type().IsRegular():
			return nil
		}
		in, err := os.Open(p)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		defer in.Close()
		_, err = copyFile(in, out, "")
		return err
	})
}

// copyFile writes r to a new file at dst (0600, synced) and returns its
// SHA-256. When want is set, a different checksum is an error and dst is
// removed.
func copyFile(r io.Reader, dst, want string) (string, error) {
	f, err := private.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(f, h), r)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if err == nil && want != "" && sum != want {
		err = fmt.Errorf("content does not match its SHA-256")
	}
	if err != nil {
		_ = os.Remove(dst)
		return "", err
	}
	return sum, private.Restrict(dst, 0o600)
}

func writeFileSync(p string, b []byte) error {
	_, err := copyFile(bytes.NewReader(b), p, "")
	return err
}

func hashFile(p string) (int64, string, error) {
	f, err := os.Open(p)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return 0, "", err
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// sqliteKind is the file kind of a SQLite path in a set ("" if none).
func sqliteKind(rel string) pipeline.FileKind {
	if rel == "instance.db" {
		return pipeline.FileInstance
	}
	if id, ok := strings.CutSuffix(strings.TrimPrefix(rel, "orgs/"), ".db"); ok && strings.HasPrefix(rel, "orgs/") && orgIDPattern.MatchString(id) {
		return pipeline.FileOrg
	}
	return ""
}

// validSetPath reports whether rel is a path a set may hold: instance.db,
// orgs/<id>.db, orgs/<id>/files/..., or certs/....
func validSetPath(rel string) bool {
	if rel == "" || path.Clean(rel) != rel || path.IsAbs(rel) || strings.HasPrefix(rel, "../") || rel == ".." ||
		strings.Contains(rel, "\\") {
		return false
	}
	if sqliteKind(rel) != "" {
		return true
	}
	parts := strings.Split(rel, "/")
	for _, p := range parts {
		if p == "." || p == ".." || p == "" {
			return false
		}
	}
	switch {
	case parts[0] == "certs" && len(parts) >= 2:
		return true
	case parts[0] == "orgs" && len(parts) >= 4 && orgIDPattern.MatchString(parts[1]) && parts[2] == "files":
		return true
	}
	return false
}

// sqliteUserVersion reads user_version from a SQLite file's header (bytes
// 60-63, big-endian), without opening it.
func sqliteUserVersion(p string) (int, error) {
	f, err := os.Open(p)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var hdr [100]byte
	if _, err := io.ReadFull(f, hdr[:]); err != nil {
		return 0, fmt.Errorf("not a SQLite file: %w", err)
	}
	if string(hdr[:16]) != "SQLite format 3\x00" {
		return 0, errors.New("not a SQLite file")
	}
	return int(int32(binary.BigEndian.Uint32(hdr[60:64]))), nil
}

// ReadManifest reads and checks the manifest of the set at dir: every path
// is one a set may hold, and SQLite files carry their kind and version.
func ReadManifest(dir string) (Manifest, error) {
	var man Manifest
	b, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if err != nil {
		return man, fmt.Errorf("%s is not a backup set: %w", dir, err)
	}
	if err := json.Unmarshal(b, &man); err != nil {
		return man, fmt.Errorf("%s: %w", ManifestName, err)
	}
	// Only an omitted version identifies a legacy set.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		return man, err
	}
	if _, present := fields["manifest_version"]; present && man.ManifestVersion != 1 {
		return man, fmt.Errorf("unsupported manifest_version %d", man.ManifestVersion)
	}
	if strings.TrimSpace(man.Version) == "" {
		return man, fmt.Errorf("%s: missing binary version", ManifestName)
	}
	if _, err := time.Parse(time.RFC3339, man.CreatedAt); err != nil {
		return man, fmt.Errorf("%s: invalid created_at: %w", ManifestName, err)
	}
	seen := map[string]bool{}
	for _, f := range man.Files {
		if !validSetPath(f.Path) || seen[f.Path] {
			return man, fmt.Errorf("%s: unexpected file %q", ManifestName, f.Path)
		}
		seen[f.Path] = true
		if k := sqliteKind(f.Path); k != f.Kind || (k != "") != (f.UserVersion != nil) {
			return man, fmt.Errorf("%s: %s: wrong kind or user_version", ManifestName, f.Path)
		}
	}
	if !seen["instance.db"] {
		return man, fmt.Errorf("%s: the set has no instance.db", ManifestName)
	}
	return man, nil
}

// Restore copies the backup set at setDir into dataDir, which must hold
// nothing but .lock; the caller holds that lock, so serve is not running.
// Before writing anything it checks every file against the manifest (no
// file missing, extra or changed) and refuses a schema newer than this
// binary. Once copying starts, a failure leaves .restoring in place so
// neither serve nor backup can use an incomplete folder.
func Restore(ctx context.Context, setDir, dataDir string) error {
	set, err := filepath.Abs(setDir)
	if err != nil {
		return err
	}
	dst, err := filepath.Abs(dataDir)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(dst)
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	for _, e := range entries {
		if e.Name() != ".lock" {
			return fmt.Errorf("restore: the data folder %s is not empty (it holds %s); restore into an empty folder", dst, e.Name())
		}
	}
	if st, err := os.Lstat(filepath.Join(set, ManifestName)); err != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("restore: %s is not a backup set: missing regular manifest", set)
	}
	man, err := ReadManifest(set)
	if err != nil {
		return fmt.Errorf("restore: %w", err)
	}

	// Check the whole set before writing anything.
	listed := map[string]ManifestFile{}
	for _, f := range man.Files {
		listed[f.Path] = f
	}
	err = filepath.WalkDir(set, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(set, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == ManifestName {
			return nil
		}
		if _, ok := listed[rel]; !ok {
			return fmt.Errorf("%s is not in the manifest", rel)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("restore: the set does not match its manifest: %w", err)
	}
	for _, f := range man.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		p := filepath.Join(set, filepath.FromSlash(f.Path))
		st, err := os.Lstat(p)
		if err != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("restore: %s is listed in the manifest but missing from the set", f.Path)
		}
		size, sum, err := hashFile(p)
		if err != nil {
			return fmt.Errorf("restore: %s: %w", f.Path, err)
		}
		if size != f.Size || sum != f.SHA256 {
			return fmt.Errorf("restore: %s does not match the manifest (SHA-256 %s, manifest %s)", f.Path, sum, f.SHA256)
		}
		if f.Kind == "" {
			continue
		}
		uv, err := sqliteUserVersion(p)
		if err != nil {
			return fmt.Errorf("restore: %s: %w", f.Path, err)
		}
		if uv != *f.UserVersion {
			return fmt.Errorf("restore: %s has schema version %d but the manifest says %d", f.Path, uv, *f.UserVersion)
		}
		ms, err := migrations(f.Kind)
		if err != nil {
			return err
		}
		if uv <= 0 {
			return fmt.Errorf("restore: %s has invalid schema version %d", f.Path, uv)
		}
		if uv > len(ms) {
			return fmt.Errorf("restore: %s schema version %d is newer than this binary (%d); restore with a newer nucleus", f.Path, uv, len(ms))
		}
	}

	if err := validateSnapshots(ctx, set, listed); err != nil {
		return fmt.Errorf("restore: %w", err)
	}
	marker, err := markRestoring(dst)
	if err != nil {
		return err
	}
	for _, f := range man.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		out := filepath.Join(dst, filepath.FromSlash(f.Path))
		if err := mkdirs(dst, path.Dir(f.Path)); err != nil {
			return fmt.Errorf("restore: %w", err)
		}
		in, err := os.Open(filepath.Join(set, filepath.FromSlash(f.Path)))
		if err != nil {
			return fmt.Errorf("restore: %w", err)
		}
		_, err = copyFile(in, out, f.SHA256)
		_ = in.Close()
		if err != nil {
			return fmt.Errorf("restore: %s: %w", f.Path, err)
		}
		if err := private.SyncDir(filepath.Dir(out)); err != nil {
			return err
		}
		// Every org keeps its files/ folder, even when the set held none.
		if f.Kind == pipeline.FileOrg {
			if err := mkdirs(dst, strings.TrimSuffix(f.Path, ".db")+"/files"); err != nil {
				return fmt.Errorf("restore: %w", err)
			}
		}
	}
	if err := stampRestore(ctx, dst); err != nil {
		return fmt.Errorf("restore: recording data epoch: %w", err)
	}
	if err := private.SyncDir(dst); err != nil {
		return err
	}
	if err := os.Remove(marker); err != nil {
		return err
	}
	return private.SyncDir(dst)
}

const restoring = ".restoring"

// markRestoring makes the empty folder dst ready for the copy and puts the
// .restoring marker in it.
func markRestoring(dst string) (string, error) {
	if err := private.RestrictExisting(dst); err != nil {
		return "", fmt.Errorf("restore: %w", err)
	}
	marker := filepath.Join(dst, restoring)
	if err := writeFileSync(marker, []byte("Restore incomplete. Retry in an empty data folder.\n")); err != nil {
		return "", err
	}
	return marker, private.SyncDir(dst)
}

func checkRestore(dir string) error {
	if _, err := os.Lstat(filepath.Join(dir, restoring)); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return err
		}
		return fmt.Errorf("%s contains .restoring: restore incomplete, retry in an empty data folder", dir)
	}
	return nil
}

func stampRestore(ctx context.Context, dst string) error {
	inst, err := openFile(ctx, pipeline.InstanceFile(), filepath.Join(dst, "instance.db"), Options{}.withDefaults())
	if err != nil {
		return err
	}
	_, err = inst.writer.ExecContext(ctx, `INSERT OR REPLACE INTO data_epoch (singleton, epoch, restored_at) VALUES (1, ?, ?)`, uuid.NewV7().String(), time.Now().UTC().Format(time.RFC3339Nano))
	return errors.Join(err, inst.close())
}

// A matching manifest alone cannot prove that it lists every registered
// database and every referenced blob. Check the snapshots before copying.
func validateSnapshots(ctx context.Context, set string, listed map[string]ManifestFile) error {
	registry, _, err := readSnapshot(ctx, filepath.Join(set, "instance.db"), true)
	if err != nil {
		return fmt.Errorf("instance.db: %w", err)
	}
	expected := map[string]bool{}
	for _, row := range registry {
		id := row.id
		rel := "orgs/" + id + ".db"
		if _, ok := listed[rel]; !ok {
			return fmt.Errorf("%s missing from manifest", rel)
		}
		expected[rel] = true
		file := filepath.Join(set, filepath.FromSlash(rel))
		if _, _, err := readSnapshot(ctx, file, false); err != nil {
			return fmt.Errorf("%s: %w", rel, err)
		}
		blobs, err := snapshotBlobs(ctx, file)
		if err != nil {
			return err
		}
		for _, blob := range blobs {
			key := "orgs/" + id + "/files/" + blob.sha
			if !shaPattern.MatchString(blob.sha) || listed[key].SHA256 != blob.sha {
				return fmt.Errorf("%s missing or wrong blob hash", key)
			}
			expected[key] = true
		}
	}
	for rel := range listed {
		if strings.HasPrefix(rel, "orgs/") && !expected[rel] {
			return fmt.Errorf("unexpected file %s", rel)
		}
	}
	return nil
}

// mkdirs creates the slash-separated folder rel under root, each new
// level 0700.
func mkdirs(root, rel string) error {
	if rel == "." {
		return nil
	}
	cur := root
	for _, part := range strings.Split(rel, "/") {
		cur = filepath.Join(cur, part)
		if err := private.Mkdir(cur, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		if err := private.SyncDir(filepath.Dir(cur)); err != nil {
			return err
		}
		if err := private.Restrict(cur, 0o700); err != nil {
			return err
		}
	}
	return nil
}
