package sqlite

import (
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
		`CREATE VIEW org_registry AS SELECT '00000000-0000-7000-8000-00000000000' || n org_id, 'Org' name, 'active' || boom status FROM ` + failsOnRow2,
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
