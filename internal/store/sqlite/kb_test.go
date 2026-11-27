package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// An org file written by the 0002 schema (story 5) migrates to 0003: Home
// keeps working, with its workspace and a Go-computed name_fold, and the
// sibling-name index refuses clashes as `conflict`.
func TestKBMigrationFromVersion2(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "orgs"), 0o750); err != nil {
		t.Fatal(err)
	}
	orgID, ws, kbID, home := uuid.NewV7().String(), uuid.NewV7().String(), uuid.NewV7().String(), uuid.NewV7().String()
	db, err := sql.Open("sqlite", dsn(filepath.Join(dir, "orgs", orgID+".db"), Options{}.withDefaults(), false))
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateTo(ctx, db, pipeline.FileOrg, 2); err != nil {
		t.Fatal(err)
	}
	at := "2026-11-01T00:00:00.000000000Z"
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO org (org_id, name, created_by, created_at) VALUES (?, 'Acme', 'r', ?)`, []any{orgID, at}},
		{`INSERT INTO workspace (org_id, workspace_id, name, created_by, created_at) VALUES (?, ?, 'Acme', 'r', ?)`, []any{orgID, ws, at}},
		{`INSERT INTO kb (org_id, kb_id, workspace_id, created_at) VALUES (?, ?, ?, ?)`, []any{orgID, kbID, ws, at}},
		{`INSERT INTO folder (org_id, folder_id, kb_id, parent_id, name, is_home, created_by, created_at)
		  VALUES (?, ?, ?, NULL, 'Home', 1, 'r', ?)`, []any{orgID, home, kbID, at}},
	} {
		if _, err := db.ExecContext(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()

	m, err := Open(ctx, dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	folders, _, err := NewKBStore(m).Tree(ctx, orgID, ws)
	if err != nil || len(folders) != 1 || folders[0].ID != home || !folders[0].IsHome || folders[0].WorkspaceID != ws {
		t.Fatalf("Home after migration = %+v, %v", folders, err)
	}
	var fold, updated string
	_ = m.Read(ctx, pipeline.OrgFile(orgID), func(q Querier) error {
		return q.QueryRowContext(ctx, `SELECT name_fold, updated_at FROM folder WHERE folder_id = ?`, home).Scan(&fold, &updated)
	})
	if fold != kb.FoldName("Home") || updated != at {
		t.Fatalf("name_fold = %q, updated_at = %q", fold, updated)
	}

	// A sibling clash under Home that reaches the index is a conflict, not a 500.
	ptx, err := m.Begin(ctx, pipeline.OrgFile(orgID))
	if err != nil {
		t.Fatal(err)
	}
	defer ptx.Rollback()
	p := ptx.Port(kb.PortKB).(kb.Port)
	f := kb.Folder{WorkspaceID: ws, KBID: kbID, ParentID: &home, Name: "Specs"}
	f.ID = uuid.NewV7().String()
	if err := p.InsertFolder(ctx, f, kb.FoldName("Specs")); err != nil {
		t.Fatal(err)
	}
	f.ID = uuid.NewV7().String()
	err = p.InsertFolder(ctx, f, kb.FoldName("SPECS"))
	var pe *pipeline.Error
	if !errors.As(err, &pe) || pe.Code != pipeline.CodeConflict || pe.Details["reason"] != "name_taken" {
		t.Fatalf("clash = %v", err)
	}
}

// A create reusing the id of a trashed row is `conflict` id_taken, not a
// primary-key failure.
func TestCreateWithTrashedIDIsRefused(t *testing.T) {
	ctx := context.Background()
	m := open(t, Options{})
	d := pipeline.New(m, pipeline.Hooks{}, nil)
	orgID := uuid.NewV7().String()
	ws, kbID, home := uuid.NewV7().String(), uuid.NewV7().String(), uuid.NewV7().String()
	if err := m.CreateOrgFile(ctx, orgID); err != nil {
		t.Fatal(err)
	}
	trashed := uuid.NewV7().String()
	ptx, _ := m.Begin(ctx, pipeline.OrgFile(orgID))
	q := ptx.(*tx).sql
	for _, s := range []string{
		`INSERT INTO org (org_id, name, created_by, created_at) VALUES ('` + orgID + `', 'Acme', 'r', 'x')`,
		`INSERT INTO workspace (org_id, workspace_id, name, created_by, created_at) VALUES ('` + orgID + `', '` + ws + `', 'Acme', 'r', 'x')`,
		`INSERT INTO kb (org_id, kb_id, workspace_id, created_at) VALUES ('` + orgID + `', '` + kbID + `', '` + ws + `', 'x')`,
		`INSERT INTO folder (org_id, folder_id, kb_id, workspace_id, parent_id, name, name_fold, is_home, created_by, created_at, updated_at)
		 VALUES ('` + orgID + `', '` + home + `', '` + kbID + `', '` + ws + `', NULL, 'Home', 'home', 1, 'r', 'x', 'x')`,
		`INSERT INTO folder (org_id, folder_id, kb_id, workspace_id, parent_id, name, name_fold, trash_unit_id, created_by, created_at, updated_at)
		 VALUES ('` + orgID + `', '` + trashed + `', '` + kbID + `', '` + ws + `', '` + home + `', 'Old', 'old', 'unit', 'r', 'x', 'x')`,
	} {
		if _, err := q.ExecContext(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	if err := ptx.Commit(); err != nil {
		t.Fatal(err)
	}
	for name, payload := range map[string]map[string]any{
		kb.CmdCreateFolder: {"orgId": orgID, "folderId": trashed, "parentId": home, "name": "Old"},
		kb.CmdCreatePage:   {"orgId": orgID, "pageId": trashed, "folderId": home, "name": "Old"},
	} {
		b, _ := json.Marshal(payload)
		_, err := d.Dispatch(ctx, pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: name, Payload: b, Actor: access.RootActor("r")})
		var pe *pipeline.Error
		if !errors.As(err, &pe) || pe.Code != pipeline.CodeConflict || pe.Details["reason"] != "id_taken" {
			t.Errorf("%s with a trashed id = %v", name, err)
		}
	}
}
