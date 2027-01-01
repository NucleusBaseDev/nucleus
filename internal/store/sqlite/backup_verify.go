package sqlite

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// checkSet reads the manifest of set and checks the whole set against it: no
// file missing, extra or changed, no schema this binary cannot open, and
// every org and blob the databases name present. It writes nothing.
func checkSet(ctx context.Context, set string) (Manifest, error) {
	if st, err := os.Lstat(filepath.Join(set, ManifestName)); err != nil || !st.Mode().IsRegular() {
		return Manifest{}, fmt.Errorf("restore: %s is not a backup set: missing regular manifest", set)
	}
	man, err := ReadManifest(set)
	if err != nil {
		return man, fmt.Errorf("restore: %w", err)
	}
	listed := map[string]ManifestFile{}
	for _, f := range man.Files {
		listed[f.Path] = f
	}
	found, err := findFiles(set, listed)
	if err != nil {
		return man, fmt.Errorf("restore: the set does not match its manifest: %w", err)
	}
	for _, f := range man.Files {
		if err := ctx.Err(); err != nil {
			return man, err
		}
		if err := checkSetFile(set, cmp.Or(found[norm.NFC.String(f.Path)], f.Path), f); err != nil {
			return man, err
		}
	}
	if err := validateSnapshots(ctx, set, listed); err != nil {
		return man, fmt.Errorf("restore: %w", err)
	}
	return man, nil
}

// fileManagerFiles are what Finder and Windows Explorer leave in a folder
// that someone opens, as they do to read the pages of a set. macOS also
// writes a "._" file beside each file it copies to some drives.
var fileManagerFiles = map[string]bool{".DS_Store": true, "desktop.ini": true, "Thumbs.db": true}

// findFiles refuses a set that holds a file its manifest doesn't list. Two
// kinds are let through, since a restore copies only what the manifest lists:
// the files of a file manager, and anything in pages/, where an app that
// opens the pages may keep its own.
//
// It returns the paths of the files in pages/ by their NFC form. Page names
// needn't be ASCII, and a copy to another disk can change their Unicode form.
func findFiles(set string, listed map[string]ManifestFile) (map[string]string, error) {
	pages := map[string]string{}
	err := filepath.WalkDir(set, func(p string, d fs.DirEntry, err error) error {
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
		if strings.HasPrefix(rel, pagesPrefix) {
			pages[norm.NFC.String(rel)] = rel
			return nil
		}
		if _, ok := listed[rel]; !ok && !fileManagerFiles[d.Name()] && !strings.HasPrefix(d.Name(), "._") {
			return fmt.Errorf("%s is not in the manifest", rel)
		}
		return nil
	})
	return pages, err
}

// checkSetFile checks one file of the set, at rel, against its manifest entry.
func checkSetFile(set, rel string, f ManifestFile) error {
	p := filepath.Join(set, filepath.FromSlash(rel))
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
		return nil
	}
	return checkSchemaVersion(p, f)
}

// checkSchemaVersion checks that the database at p has the schema version its
// manifest entry says, and one this binary can open.
func checkSchemaVersion(p string, f ManifestFile) error {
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
	if newest := ms[len(ms)-1].last; uv > newest {
		return fmt.Errorf("restore: %s schema version %d is newer than this binary (%d); restore with a newer nucleus", f.Path, uv, newest)
	}
	if _, err := pending(ms, f.Kind, uv); err != nil {
		return fmt.Errorf("restore: %s: %w", f.Path, err)
	}
	return nil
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
