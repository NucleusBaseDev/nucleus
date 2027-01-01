package sqlite

// Backup sets and restore (AD-21, FR-83, FR-84). A set is one folder:
//
//	instance.db              online snapshot (VACUUM INTO)
//	orgs/<id>.db             online snapshot of every org in that snapshot's org_registry
//	orgs/<id>/files/<sha256> the blobs the org snapshot's file rows name,
//	                         each checked against its name
//	certs/...                copied
//	pages/...                a Markdown copy of each page, for reading only,
//	                         made from the snapshots above
//	manifest.json            binary version, creation time, and each file's
//	                         path, size, SHA-256 and, for SQLite files, kind
//	                         and user_version
//
// Backup reads the live files only through read-only SQLite connections: it
// never takes data/.lock, never migrates and never writes a live file, so it
// runs the same whether serve is running or not. Restore writes into an
// empty data folder whose .lock the caller holds.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// afterOrgSnapshot, when set (tests only), runs between an org's snapshot
// and the copy of its blobs.
var afterOrgSnapshot func(orgID string)

// beforeBackupInstanceStat lets tests interleave a restore with the first
// observation of instance.db.
var beforeBackupInstanceStat func()

// Tests inject a directory flush failure after the files have been copied.
var syncBackupDir = private.SyncDir

// SetNameLayout names a set folder by its UTC creation time.
const SetNameLayout = "2006-01-02_15-04-05"

// BackupSet is a backup that was taken.
type BackupSet struct {
	Path string
	// PagesMissing is how many pages have no Markdown copy, because their
	// content couldn't be rendered. The databases in the set have them.
	PagesMissing int
}

// Backup writes a consistent backup set of dataDir into a new folder
// outParent/<YYYY-MM-DD_HH-MM-SS> (UTC, from now). Folders are 0700 and files
// 0600. On any failure the partial set is removed.
func Backup(ctx context.Context, dataDir, outParent, binaryVersion string, now time.Time) (_ BackupSet, err error) {
	src, err := filepath.Abs(dataDir)
	if err != nil {
		return BackupSet{}, err
	}
	if err := checkBackupSource(src); err != nil {
		return BackupSet{}, err
	}
	now = now.UTC()
	set, parents, err := createSet(src, outParent, now)
	if err != nil {
		return BackupSet{}, err
	}
	defer func() {
		if err != nil {
			err = hidePageNames(set, err)
			_ = os.RemoveAll(set)
		}
	}()
	if err := private.Restrict(set, 0o700); err != nil {
		return BackupSet{}, err
	}
	registry, versions, err := takeSnapshots(ctx, src, set)
	if err != nil {
		return BackupSet{}, err
	}
	if err := copyTree(filepath.Join(src, "certs"), filepath.Join(set, "certs")); err != nil {
		return BackupSet{}, fmt.Errorf("backup: certs: %w", err)
	}
	missing, err := writePages(ctx, set, registry, versions)
	if err != nil {
		return BackupSet{}, fmt.Errorf("backup: pages: %w", err)
	}
	man := Manifest{ManifestVersion: manifestVersion, Version: binaryVersion, CreatedAt: now.Format(time.RFC3339), PagesMissing: missing}
	if err := finishSet(set, man, versions, parents); err != nil {
		return BackupSet{}, err
	}
	return BackupSet{Path: set, PagesMissing: missing}, nil
}

// checkBackupSource refuses a folder that holds no Nucleus data, or only
// part of a restore.
func checkBackupSource(src string) error {
	// Observe instance.db *before* checking the marker. Restore requires an
	// empty directory, so once the file exists a restore can only be one
	// already in progress. That restore keeps its marker until publication.
	if beforeBackupInstanceStat != nil {
		beforeBackupInstanceStat()
	}
	st, statErr := os.Stat(filepath.Join(src, "instance.db"))
	if err := checkRestore(src); err != nil {
		return err
	}
	if statErr != nil || !st.Mode().IsRegular() {
		return fmt.Errorf("backup: %s has no instance.db; is it a Nucleus data folder?", src)
	}
	return nil
}

// createSet creates the empty folder of the set taken at now, and returns
// its path and the directories above it that need a sync. An existing set
// is an error, so the caller only ever removes a folder of its own.
func createSet(src, outParent string, now time.Time) (string, []string, error) {
	set, err := filepath.Abs(filepath.Join(outParent, now.Format(SetNameLayout)))
	if err != nil {
		return "", nil, err
	}
	// Checked before anything is created: a refused --out leaves the data
	// folder untouched.
	if within(src, set) {
		return "", nil, fmt.Errorf("backup: the set %s would be inside the data folder %s", set, src)
	}
	// Record the first existing ancestor before MkdirAll. Its new child
	// needs to be durable too, even when several levels are missing.
	var parents []string
	for dir := filepath.Dir(set); ; dir = filepath.Dir(dir) {
		parents = append(parents, dir)
		_, err := os.Stat(dir)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrNotExist) || dir == filepath.Dir(dir) {
			return "", nil, fmt.Errorf("backup: %w", err)
		}
	}
	slices.Reverse(parents)
	if err := private.MkdirAll(outParent, 0o700); err != nil {
		return "", nil, fmt.Errorf("backup: %w", err)
	}
	if err := private.Mkdir(set, 0o700); err != nil {
		return "", nil, fmt.Errorf("backup: %w", err)
	}
	return set, parents, nil
}

// takeSnapshots writes the snapshots of instance.db and of every org, with
// the orgs' blobs, into set. It returns the orgs, and the schema version of
// each snapshot by its path in the set.
func takeSnapshots(ctx context.Context, src, set string) ([]snapshotOrg, map[string]int, error) {
	// instance.db first; the orgs to take are the ones its snapshot lists,
	// so an org created after it is in neither.
	out := filepath.Join(set, "instance.db")
	if err := snapshot(ctx, filepath.Join(src, "instance.db"), out); err != nil {
		return nil, nil, fmt.Errorf("backup: instance.db: %w", err)
	}
	registry, version, err := readSnapshot(ctx, out, true)
	if err != nil {
		return nil, nil, fmt.Errorf("backup: instance.db: %w", err)
	}
	versions := map[string]int{"instance.db": version}
	if len(registry) > 0 {
		if err := private.Mkdir(filepath.Join(set, "orgs"), 0o700); err != nil {
			return nil, nil, err
		}
	}
	for _, row := range registry {
		if versions["orgs/"+row.id+".db"], err = backupOrg(ctx, src, set, row); err != nil {
			return nil, nil, err
		}
	}
	return registry, versions, nil
}

// backupOrg writes one org's snapshot and blobs into set, and returns the
// snapshot's schema version.
func backupOrg(ctx context.Context, src, set string, row snapshotOrg) (int, error) {
	id := row.id
	rel := "orgs/" + id + ".db"
	live, err := liveOrgFile(src, row)
	if err != nil {
		return 0, fmt.Errorf("backup: %s is in org_registry but its file is missing: %w", rel, err)
	}
	out := filepath.Join(set, "orgs", id+".db")
	if err := snapshot(ctx, live, out); err != nil {
		return 0, fmt.Errorf("backup: %s: %w", rel, err)
	}
	_, version, err := readSnapshot(ctx, out, false)
	if err != nil {
		return 0, fmt.Errorf("backup: %s: %w", rel, err)
	}
	if afterOrgSnapshot != nil {
		afterOrgSnapshot(id)
	}
	if err := copyBlobs(ctx, out, live, filepath.Join(filepath.Dir(live), id, "files"), filepath.Join(set, "orgs", id, "files")); err != nil {
		return 0, fmt.Errorf("backup: orgs/%s/files: %w", id, err)
	}
	return version, nil
}

// liveOrgFile finds an org's live database. A trashed organization's file is
// in trash/orgs/ (AD-28). The set keeps it under orgs/: after a restore of
// the set, startup reconciliation moves it back to the trash.
func liveOrgFile(src string, row snapshotOrg) (string, error) {
	live := OrgFilePath(src, row.id, row.status)
	// A registry commit and its file move can straddle the snapshot.
	if _, err := os.Stat(live); errors.Is(err, os.ErrNotExist) {
		other := "trashed"
		if row.status == "trashed" {
			other = "active"
		}
		live = OrgFilePath(src, row.id, other)
	}
	_, err := os.Stat(live)
	return live, err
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

// OrgFilePath maps an active or trashed registry row to its database.
func OrgFilePath(root, id, status string) string {
	if status == "trashed" {
		return filepath.Join(root, "trash", "orgs", id+".db")
	}
	return filepath.Join(root, "orgs", id+".db")
}
