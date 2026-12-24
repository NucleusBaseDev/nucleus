package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// failsOnRow2 is a two-row source whose second row cannot be read: n is the
// row number, and boom overflows on row 2 (it is evaluated row by row).
const failsOnRow2 = `(SELECT n, CASE WHEN n = 2 THEN abs(-9223372036854775807 - (n - 1)) ELSE '' END boom
	FROM (SELECT 1 n UNION ALL SELECT 2))`

const partialReadError = "integer overflow"

// A backfill whose read fails partway returns the error instead of working
// on the rows it got. A temp view stands in for the table it reads.
func TestBackfillsRefusePartialReads(t *testing.T) {
	for _, c := range []struct {
		name, view string
		from       int // the schema version the backfill's migration starts at
		step       func(context.Context, *sql.Tx) error
	}{
		{"links of pages", `page AS SELECT 'o' org_id, 'p' || n page_id, 'u' created_by, '{}' || boom content FROM ` + failsOnRow2, 4, nil},
		{"links of issues", `issue AS SELECT 'o' org_id, 'i' || n issue_id, 'u' created_by, '{}' || boom description FROM ` + failsOnRow2, 4, nil},
		{"search of pages", `page AS SELECT 'o' org_id, 'p' || n page_id, '{}' || boom content FROM ` + failsOnRow2, 17, nil},
		{"search of issues", `issue AS SELECT 'o' org_id, 'i' || n issue_id, '{}' || boom description FROM ` + failsOnRow2, 17, nil},
		{"limits of folder names", `folder AS SELECT 'f' || n folder_id, NULL parent_id, 'Name' || boom name, NULL trash_unit_id, n created_at FROM ` + failsOnRow2, 7, nil},
		{"limits of page names", `page AS SELECT 'p' || n page_id, 'f' folder_id, 'Name' || boom name, NULL trash_unit_id, n created_at FROM ` + failsOnRow2, 7, nil},
		{"limits of issue titles", `issue AS SELECT 'i' || n issue_id, 'Title' || boom title FROM ` + failsOnRow2, 7, nil},
		// Migration 3 makes the folder table itself, so its step runs alone.
		{"folder names", `folder AS SELECT 'f' || n folder_id, 'Name' || boom name, '' name_fold FROM ` + failsOnRow2, 3, refoldFolderNames},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			db, err := sql.Open("sqlite", dsn(filepath.Join(t.TempDir(), "org.db"), Options{}.withDefaults(), false))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			db.SetMaxOpenConns(1) // the temp view belongs to one connection
			if err := migrateTo(ctx, db, pipeline.FileOrg, c.from); err != nil {
				t.Fatal(err)
			}
			for _, q := range []string{
				`INSERT INTO org (org_id, name, created_by, created_at) VALUES ('o', 'Org', 'u', 'a')`,
				`CREATE TEMP VIEW ` + c.view,
			} {
				if _, err := db.ExecContext(ctx, q); err != nil {
					t.Fatal(err)
				}
			}
			if c.step != nil {
				tx, err := db.BeginTx(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = tx.Rollback() }()
				if err := c.step(ctx, tx); err == nil || !strings.Contains(err.Error(), partialReadError) {
					t.Fatalf("step = %v, want the read error", err)
				}
				return
			}
			before := schemaOf(t, db)
			if err := migrateTo(ctx, db, pipeline.FileOrg, c.from+1); err == nil || !strings.Contains(err.Error(), partialReadError) {
				t.Fatalf("migration = %v, want the read error", err)
			}
			if after := schemaOf(t, db); !slices.Equal(after, before) {
				t.Fatalf("the failed migration changed the file: %v -> %v", before, after)
			}
		})
	}
}

// A backup or restore whose read of a snapshot fails partway fails, instead
// of taking the organizations or blobs it got as all of them.
func TestSnapshotReadsRefusePartialReads(t *testing.T) {
	file := filepath.Join(t.TempDir(), "instance.db")
	db, err := openWritable(file)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{
		`CREATE VIEW org_registry AS SELECT '00000000-0000-7000-8000-00000000000' || n org_id, 'active' || boom status FROM ` + failsOnRow2,
		// The second blob has no name, which does not scan.
		`CREATE TABLE file (sha256 TEXT, file_id TEXT, name TEXT)`,
		`INSERT INTO file VALUES ('a', 'f1', 'x'), ('b', 'f2', NULL)`,
	} {
		if _, err := db.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := readSnapshot(t.Context(), file, true); err == nil || !strings.Contains(err.Error(), partialReadError) {
		t.Errorf("organizations: %v, want the read error", err)
	}
	if _, err := snapshotBlobs(t.Context(), file); err == nil || !strings.Contains(err.Error(), "NULL") {
		t.Errorf("blobs: %v, want the scan error", err)
	}
}

// schemaOf is the file's schema version and the names of its objects.
func schemaOf(t *testing.T, db *sql.DB) []string {
	t.Helper()
	var version, names string
	if err := db.QueryRowContext(context.Background(), `PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(context.Background(),
		`SELECT group_concat(name) FROM (SELECT name FROM main.sqlite_master ORDER BY name)`).Scan(&names); err != nil {
		t.Fatal(err)
	}
	return []string{version, names}
}

// Changing an attribute's options fails, and keeps the old ones, when the
// issues' values cannot all be read.
func TestSetAttributeOptionsRefusesAPartialRead(t *testing.T) {
	e := newTrashEnv(t)
	orgID, attr := newID(), newID()
	e.run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Acme"})
	e.run(issues.CmdDefineAttribute, map[string]any{"orgId": orgID, "attributeId": attr, "name": "Size",
		"type": issues.AttrTypeSelect, "options": []string{"Small", "Large"}})

	f, err := e.m.acquire(e.ctx, pipeline.OrgFile(orgID), false)
	if err != nil {
		t.Fatal(err)
	}
	// The writer pool holds one connection, so the command sees the view.
	// Row 1 keeps its value: only the failed read can refuse the command.
	_, err = f.writer.ExecContext(e.ctx, `CREATE TEMP VIEW issue_attr AS SELECT '`+orgID+`' org_id, '`+attr+`' attr_id,
		'i' || n issue_id, '"Small"' || boom value FROM `+failsOnRow2)
	e.m.release(f)
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"orgId": orgID, "attributeId": attr, "options": []string{"Small", "Medium"}})
	if _, err := e.d.Dispatch(e.ctx, pipeline.Envelope{CommandID: newID(), Name: issues.CmdSetAttributeOptions, Payload: payload, Actor: e.root}); err == nil {
		t.Error("the options changed although the values could not be read")
	}
	defs, err := NewIssuesStore(e.m).AttributeDefs(e.ctx, orgID)
	if err != nil || len(defs) != 1 || !slices.Equal(defs[0].Options, []string{"Small", "Large"}) {
		t.Fatalf("definitions = %+v, %v; want the old options", defs, err)
	}
}
