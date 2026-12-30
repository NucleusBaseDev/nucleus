package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

var fileKinds = []pipeline.FileKind{pipeline.FileInstance, pipeline.FileOrg}

// newestVersion is the schema version of a new file.
func newestVersion(t *testing.T, kind pipeline.FileKind) int {
	t.Helper()
	ms, err := migrations(kind)
	if err != nil {
		t.Fatal(err)
	}
	return ms[len(ms)-1].last
}

// newFile opens an empty database file.
func newFile(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", dsn(filepath.Join(t.TempDir(), "x.db"), Options{}.withDefaults(), false))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func userVersion(t *testing.T, db *sql.DB) int {
	t.Helper()
	var v int
	if err := db.QueryRowContext(t.Context(), "PRAGMA user_version").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// The v1 scripts make the schema the scripts they replaced made. testdata
// holds the schemaLines of files built by those 36 scripts, so the files
// written before v1 and after it stay alike. It never changes, whatever later
// scripts add.
func TestV1MakesTheSchemaOfTheScriptsItReplaced(t *testing.T) {
	for kind, last := range map[pipeline.FileKind]int{pipeline.FileInstance: 14, pipeline.FileOrg: 22} {
		t.Run(string(kind), func(t *testing.T) {
			ms, err := migrations(kind)
			if err != nil {
				t.Fatal(err)
			}
			if ms[0].first != 1 || ms[0].last != last {
				t.Fatalf("v1 covers %d to %d, want 1 to %d", ms[0].first, ms[0].last, last)
			}
			db := newFile(t)
			if err := applyMigrations(t.Context(), db, kind, ms[:1], goSteps[kind]); err != nil {
				t.Fatal(err)
			}
			if v := userVersion(t, db); v != last {
				t.Errorf("version = %d, want %d", v, last)
			}
			got, err := schemaLines(t.Context(), db)
			if err != nil {
				t.Fatal(err)
			}
			b, err := os.ReadFile("testdata/v1_schema_" + string(kind) + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Split(strings.TrimSpace(string(b)), "\n")
			for _, l := range want {
				if !slices.Contains(got, l) {
					t.Errorf("missing: %s", l)
				}
			}
			for _, l := range got {
				if !slices.Contains(want, l) {
					t.Errorf("unexpected: %s", l)
				}
			}
			if !t.Failed() && !slices.Equal(got, want) {
				t.Error("the objects of a table were made in another order")
			}
		})
	}
}

func TestNewInstanceHasOneDataEpoch(t *testing.T) {
	epochs := map[string]bool{}
	for range 2 {
		m := open(t, Options{})
		err := m.Read(t.Context(), pipeline.InstanceFile(), func(q Querier) error {
			var n int
			var epoch string
			var restored sql.NullString
			if err := q.QueryRowContext(t.Context(), `SELECT count(*), max(epoch), max(restored_at) FROM data_epoch`).Scan(&n, &epoch, &restored); err != nil {
				return err
			}
			if id, err := uuid.Parse(epoch); n != 1 || err != nil || id.String() != epoch || restored.Valid {
				t.Errorf("%d rows, epoch %q (%v), restored %v", n, epoch, err, restored)
			}
			epochs[epoch] = true
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(epochs) != 2 {
		t.Errorf("two instances share an epoch: %v", epochs)
	}
}

// A Go step left at a version no script ends at would never run.
func TestGoStepsBelongToAScript(t *testing.T) {
	for kind, steps := range goSteps {
		ms, err := migrations(kind)
		if err != nil {
			t.Fatal(err)
		}
		for v := range steps {
			if !slices.ContainsFunc(ms, func(m migration) bool { return m.last == v }) {
				t.Errorf("%s: no script ends at version %d", kind, v)
			}
		}
	}
}

func TestReadMigrations(t *testing.T) {
	merged := map[string]string{"v1": "build A", "v1_1": "build B"}
	for name, c := range map[string]struct {
		files []string
		want  string // the ranges read, or the refusal
	}{
		"sprint scripts":       {[]string{"0001_a.sql", "0002_b.sql"}, "1-1 2-2"},
		"merged and sprint":    {[]string{"0024_c.sql", "0001_0022_v1.sql", "0023_b.sql"}, "1-22 23-23 24-24"},
		"two merged":           {[]string{"0001_0022_v1.sql", "0023_0025_v1_1.sql"}, "1-22 23-25"},
		"none":                 {nil, "no scripts"},
		"not from 1":           {[]string{"0002_b.sql"}, "expected version 1, found 0002_b.sql"},
		"gap":                  {[]string{"0001_0022_v1.sql", "0024_b.sql"}, "expected version 23, found 0024_b.sql"},
		"gap between ranges":   {[]string{"0001_0022_v1.sql", "0024_0025_v1_1.sql"}, "expected version 23, found 0024_0025_v1_1.sql"},
		"a replaced script":    {[]string{"0001_0022_v1.sql", "0022_b.sql"}, "expected version 23, found 0022_b.sql"},
		"overlapping ranges":   {[]string{"0001_0022_v1.sql", "0022_0025_v1_1.sql"}, "expected version 23, found 0022_0025_v1_1.sql"},
		"the same number":      {[]string{"0001_a.sql", "0001_b.sql"}, "expected version 2, found 0001_"},
		"reversed range":       {[]string{"0001_a.sql", "0025_0023_v1.sql"}, "its last version must be above its first"},
		"range of one":         {[]string{"0001_0001_v1.sql"}, "its last version must be above its first"},
		"no build to go back":  {[]string{"0001_0022_v2.sql"}, "lastBefore does not say"},
		"version 0":            {[]string{"0000_a.sql"}, "expected version 1, found 0000_a.sql"},
		"no number":            {[]string{"init.sql"}, "name must be NNNN_name.sql"},
		"short number":         {[]string{"1_a.sql"}, "name must be NNNN_name.sql"},
		"no name":              {[]string{"0001_0022.sql"}, "name must be NNNN_name.sql"},
		"a name with a number": {[]string{"0001_2fa.sql"}, "name must be NNNN_name.sql"},
	} {
		t.Run(name, func(t *testing.T) {
			fsys := fstest.MapFS{"m": {Mode: os.ModeDir}}
			for _, f := range c.files {
				fsys["m/"+f] = &fstest.MapFile{Data: []byte("SELECT 1")}
			}
			ms, err := readMigrations(fsys, "m", merged)
			var got []string
			for _, m := range ms {
				got = append(got, fmt.Sprintf("%d-%d", m.first, m.last))
			}
			if err != nil {
				if !strings.Contains(err.Error(), c.want) {
					t.Fatalf("err = %v, want %q", err, c.want)
				}
			} else if s := strings.Join(got, " "); s != c.want {
				t.Fatalf("ranges = %s, want %s", s, c.want)
			}
		})
	}
}

// laterRelease is v1 as version 1 to 3, a release merged from 4 to 6, and a
// sprint script after it.
func laterRelease(t *testing.T) []migration {
	t.Helper()
	ms, err := readMigrations(fstest.MapFS{
		"m/0001_0003_v1.sql":   {Data: []byte(`CREATE TABLE a (x TEXT) STRICT`)},
		"m/0004_0006_v1_1.sql": {Data: []byte(`CREATE TABLE b (x TEXT) STRICT; INSERT INTO a VALUES ('merged')`)},
		"m/0007_c.sql":         {Data: []byte(`CREATE TABLE c (x TEXT) STRICT`)},
	}, "m", map[string]string{"v1": "build A", "v1_1": "build B"})
	if err != nil {
		t.Fatal(err)
	}
	return ms
}

// A file goes through a merged script whole, or not at all.
func TestMergedScripts(t *testing.T) {
	for _, c := range []struct {
		from    int
		want    string // the tables afterwards
		refusal string
	}{
		{from: 0, want: "a,b,c"},
		{from: 1, refusal: "whose 0001_0003_v1.sql runs versions 1 to 3 as one: open the data with Nucleus built from build A"},
		{from: 2, refusal: "build A"},
		{from: 3, want: "a,b,c"},
		{from: 4, refusal: "whose 0004_0006_v1_1.sql runs versions 4 to 6 as one: open the data with Nucleus built from build B"},
		{from: 5, refusal: "build B"},
		{from: 6, want: "a,c"},
		{from: 7, want: "a"},
		{from: 8, refusal: "is newer than this binary (7)"},
		{from: -1, refusal: "invalid schema version -1"},
	} {
		t.Run(fmt.Sprint(c.from), func(t *testing.T) {
			db := newFile(t)
			if c.from != 0 {
				if _, err := db.Exec(fmt.Sprintf(`CREATE TABLE a (x TEXT) STRICT; PRAGMA user_version = %d`, c.from)); err != nil {
					t.Fatal(err)
				}
			}
			err := applyMigrations(t.Context(), db, pipeline.FileOrg, laterRelease(t), nil)
			if c.refusal != "" {
				if codeOf(err) != pipeline.CodeUnavailable || !strings.Contains(err.Error(), c.refusal) {
					t.Fatalf("err = %v, want %q", err, c.refusal)
				}
				if v := userVersion(t, db); v != c.from {
					t.Fatalf("the refused file went to version %d", v)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var tables string
			if err := db.QueryRow(`SELECT group_concat(name, ',' ORDER BY name) FROM sqlite_schema`).Scan(&tables); err != nil {
				t.Fatal(err)
			}
			if v := userVersion(t, db); tables != c.want || v != 7 {
				t.Fatalf("tables %s at version %d, want %s at 7", tables, v, c.want)
			}
		})
	}
}

// A script whose Go step fails leaves the file at the version before it.
func TestFailedMigrationChangesNothing(t *testing.T) {
	db := newFile(t)
	broken := errors.New("broken")
	steps := map[int]goStep{6: func(context.Context, *sql.Tx) error { return broken }}
	err := applyMigrations(t.Context(), db, pipeline.FileOrg, laterRelease(t), steps)
	if !errors.Is(err, broken) || !strings.Contains(err.Error(), "org/0004_0006_v1_1.sql: go step") {
		t.Fatalf("err = %v", err)
	}
	var n int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM sqlite_schema) + (SELECT count(*) FROM a)`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if v := userVersion(t, db); v != 3 || n != 1 {
		t.Fatalf("version %d, %d objects and rows; want 3 and table a alone", v, n)
	}
}

// Every version the v1 scripts replaced is refused, naming the build that can
// upgrade it.
func TestFilesOlderThanV1AreRefused(t *testing.T) {
	for _, kind := range fileKinds {
		ms, err := migrations(kind)
		if err != nil {
			t.Fatal(err)
		}
		for v := 1; v < ms[0].last; v++ {
			db := newFile(t)
			if _, err := db.Exec(fmt.Sprintf("PRAGMA user_version = %d", v)); err != nil {
				t.Fatal(err)
			}
			want := fmt.Sprintf("%s schema version %d is too old", kind, v)
			err := migrate(t.Context(), db, kind)
			if codeOf(err) != pipeline.CodeUnavailable || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "commit 8a97b1f") {
				t.Errorf("%s %d: %v", kind, v, err)
			}
			if got := userVersion(t, db); got != v {
				t.Errorf("%s %d went to %d", kind, v, got)
			}
		}
	}
}
