package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// copyCheckDir names a private, restored copy of a data set to check. The
// check opens the copy's databases in place, so never name live data or a
// backup set.
const copyCheckDir = "NUCLEUS_COPY_CHECK_DIR"

// The databases of a real data set, already at the newest version, open on
// this binary with nothing changed. README, "Check a copy of production data",
// says how to make the copy. The output holds counts, versions and results only.
func TestCopyOpensUnchanged(t *testing.T) {
	dir := os.Getenv(copyCheckDir)
	if dir == "" {
		t.Skip("set " + copyCheckDir + " to a restored private copy")
	}
	report, err := checkCopy(t.Context(), dir)
	for _, l := range report {
		t.Log(l)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// copiedDB is a database of the copy, under a name that says nothing about
// whose it is.
type copiedDB struct {
	name, path string
	ref        pipeline.FileRef
}

// checkCopy reports the version of every database in dir, and refuses to go
// on unless all are at the newest. Then it opens each as the server does and
// compares its schema and every row with what they were, and its schema with
// a new file's.
func checkCopy(ctx context.Context, dir string) (report []string, err error) {
	if _, err := os.Stat(filepath.Join(dir, ManifestName)); !errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("this is a backup set: restore it into an empty folder and check that")
	}
	dbs, err := copiedDBs(ctx, dir)
	if err != nil {
		return nil, err
	}
	old := 0
	for _, d := range dbs {
		v, err := sqliteUserVersion(d.path)
		if err != nil {
			return report, d.hide(err)
		}
		ms, err := migrations(d.ref.Kind)
		if err != nil {
			return report, err
		}
		newest, result := ms[len(ms)-1].last, "ok"
		if v != newest {
			old++
			result = "FAIL"
		}
		report = append(report, fmt.Sprintf("before opening: %s at version %d, newest %d: %s", d.name, v, newest, result))
	}
	if old > 0 {
		return report, fmt.Errorf("%d of %d databases are not at the newest version; none was opened", old, len(dbs))
	}
	for _, d := range dbs {
		result, err := checkOpen(ctx, d)
		if err != nil {
			return report, d.hide(err)
		}
		report = append(report, result)
	}
	return append(report, fmt.Sprintf("PASS: %d databases opened unchanged", len(dbs))), nil
}

// copiedDBs lists instance.db and the organizations its registry names, each
// where its status or a restore puts it.
func copiedDBs(ctx context.Context, dir string) ([]copiedDB, error) {
	inst := copiedDB{"instance", filepath.Join(dir, "instance.db"), pipeline.InstanceFile()}
	db, err := openReadOnly(inst.path)
	if err != nil {
		return nil, inst.hide(err)
	}
	defer db.Close()
	registry, err := readRegistry(ctx, db)
	if err != nil {
		return nil, inst.hide(err)
	}
	out := []copiedDB{inst}
	for i, o := range registry {
		d := copiedDB{fmt.Sprintf("organization %d (%s)", i+1, o.status), OrgFilePath(dir, o.id, "active"), pipeline.OrgFile(o.id)}
		if _, err := os.Stat(d.path); err != nil {
			d.path = OrgFilePath(dir, o.id, "trashed")
		}
		if _, err := os.Stat(d.path); err != nil {
			return nil, fmt.Errorf("%s has no file in the copy", d.name)
		}
		out = append(out, d)
	}
	return out, nil
}

// hide keeps the file's path and id out of an error.
func (d copiedDB) hide(err error) error {
	s := err.Error()
	for _, secret := range []string{d.path, filepath.ToSlash(d.path), filepath.Dir(d.path), d.ref.OrgID} {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, "…")
		}
	}
	return fmt.Errorf("%s: %s", d.name, s)
}

// checkOpen opens d as the server does and reports what it holds.
func checkOpen(ctx context.Context, d copiedDB) (string, error) {
	before, err := readContents(ctx, d.path)
	if err != nil {
		return "", err
	}
	f, err := openFile(ctx, d.ref, d.path, Options{}.withDefaults())
	if err != nil {
		return "", err
	}
	if err := f.close(); err != nil {
		return "", err
	}
	after, err := readContents(ctx, d.path)
	if err != nil {
		return "", err
	}
	if !slices.Equal(after.schema, before.schema) || after.version != before.version {
		return "", errors.New("FAIL: opening it changed the schema")
	}
	if after.rows != before.rows || after.sum != before.sum {
		return "", errors.New("FAIL: opening it changed the data")
	}
	fresh, err := freshSchema(ctx, d.ref.Kind)
	if err != nil {
		return "", err
	}
	if !slices.Equal(after.schema, fresh) {
		return "", errors.New("FAIL: its schema is not the one of a new file")
	}
	return fmt.Sprintf("after opening: %s at version %d: %d schema objects and %d rows in %d tables unchanged, schema as a new file's: ok",
		d.name, after.version, len(after.schema), after.rows, after.tables), nil
}

// contents is what a database holds: its schema, and a SHA-256 of every row
// of every table.
type contents struct {
	version, tables, rows int
	schema                []string
	sum                   string
}

func readContents(ctx context.Context, path string) (contents, error) {
	db, err := openReadOnly(path)
	if err != nil {
		return contents{}, err
	}
	defer db.Close()
	var c contents
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&c.version); err != nil {
		return c, err
	}
	if c.schema, err = schemaLines(ctx, db); err != nil {
		return c, err
	}
	names, err := queryRows(ctx, db, scanText, `SELECT name FROM sqlite_schema WHERE type = 'table' ORDER BY name`)
	if err != nil {
		return c, err
	}
	c.tables = len(names)
	hash := sha256.New()
	for _, name := range names {
		_, _ = fmt.Fprintf(hash, "table %s\n", name)
		err := eachRow(ctx, db, func(row scanner) error {
			line, err := scanLine(row)
			if err != nil {
				return err
			}
			c.rows++
			_, _ = fmt.Fprintln(hash, line)
			return nil
		}, `SELECT * FROM "`+name+`"`)
		if err != nil {
			return c, err
		}
	}
	c.sum = hex.EncodeToString(hash.Sum(nil))
	return c, nil
}

// freshSchema is the schema of a new file.
func freshSchema(ctx context.Context, kind pipeline.FileKind) ([]string, error) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1) // each connection has its own memory
	if err := migrate(ctx, db, kind); err != nil {
		return nil, err
	}
	return schemaLines(ctx, db)
}

// The check passes on a restored set with an active and a trashed
// organization, names neither, and fails on a set it must not open.
func TestCheckCopy(t *testing.T) {
	e := newBackupEnv(t)
	active, trashed := e.populate()
	set := mustBackup(t, e.dir, t.TempDir())
	restored := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		if err := Restore(t.Context(), set, dir); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	private := func(t *testing.T, dir, text string) {
		t.Helper()
		for _, s := range []string{active.id, trashed.id, "Acme", dir, filepath.ToSlash(dir)} {
			if strings.Contains(text, s) {
				t.Errorf("the report names %q:\n%s", s, text)
			}
		}
	}

	t.Run("unchanged", func(t *testing.T) {
		dir := restored(t)
		report, err := checkCopy(t.Context(), dir)
		text := strings.Join(report, "\n")
		private(t, dir, text)
		if err != nil || strings.Count(text, "before opening: ") != 3 || strings.Count(text, "after opening: ") != 3 ||
			!strings.HasSuffix(text, "PASS: 3 databases opened unchanged") {
			t.Fatalf("%v\n%s", err, text)
		}
	})
	t.Run("a backup set", func(t *testing.T) {
		if _, err := checkCopy(t.Context(), set); err == nil || !strings.Contains(err.Error(), "this is a backup set") {
			t.Fatalf("err = %v", err)
		}
	})
	for name, c := range map[string]struct{ sql, want string }{
		"an older version": {`PRAGMA user_version = 21`, "1 of 3 databases are not at the newest version; none was opened"},
		"another schema":   {`CREATE INDEX extra ON page (name)`, "its schema is not the one of a new file"},
		"no such file":     {"", "has no file in the copy"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := restored(t)
			file := OrgFilePath(dir, active.id, "active")
			if c.sql == "" {
				if err := os.Remove(file); err != nil {
					t.Fatal(err)
				}
			} else {
				db, err := openWritable(file)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := db.Exec(c.sql); err != nil {
					t.Fatal(err)
				}
				_ = db.Close()
			}
			report, err := checkCopy(t.Context(), dir)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
			private(t, dir, strings.Join(report, "\n")+err.Error())
		})
	}
}
