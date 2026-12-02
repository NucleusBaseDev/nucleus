package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func TestGroupFingerprintEncodingCompatibility(t *testing.T) {
	for _, tc := range []struct {
		kind, id, block, at, linkID string
		content, explicit           bool
	}{
		{"page", "page-id", "", "2026-11-01T00:00:00.000000000Z", "link-id", true, false},
		{"quoted\"\\", "line\nbreak", "\x00", "雪", "", false, true},
		{"", "", "", "", "", false, false},
	} {
		want := fmt.Sprintf("%q %q %q %q %t %t %q\n", tc.kind, tc.id, tc.block, tc.at, tc.content, tc.explicit, tc.linkID)
		got := string(appendGroupFingerprint(nil, tc.kind, tc.id, tc.block, tc.at, tc.content, tc.explicit, tc.linkID))
		if got != want {
			t.Errorf("encoding = %q, want %q", got, want)
		}
	}
}

// Pages and issue descriptions saved before the link table existed (an
// org file at schema 4) get their content links when the file migrates to
// 0005: references to existing items are stored, a section link keeps a
// heading that exists, and bogus ids are skipped.
func TestLinksBackfillFromVersion4(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "orgs"), 0o750); err != nil {
		t.Fatal(err)
	}
	id := func() string { return uuid.NewV7().String() }
	orgID, ws, kbID, home := id(), id(), id(), id()
	pageA, pageB, heading, gone := id(), id(), id(), id()
	project, status, typ, issue := id(), id(), id(), id()
	db, err := sql.Open("sqlite", dsn(filepath.Join(dir, "orgs", orgID+".db"), Options{}.withDefaults(), false))
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateTo(ctx, db, pipeline.FileOrg, 4); err != nil {
		t.Fatal(err)
	}
	at := "2026-11-01T00:00:00.000000000Z"
	para := func(inline string) string {
		return `{"type":"paragraph","attrs":{"id":"` + id() + `"},"content":[` + inline + `]}`
	}
	tree := func(blocks ...string) string {
		s := `{"schemaVersion":1,"content":[`
		for i, b := range blocks {
			if i > 0 {
				s += ","
			}
			s += b
		}
		return s + `]}`
	}
	contentB := tree(`{"type":"heading","attrs":{"id":"` + heading + `","level":2},"content":[{"type":"text","text":"Setup"}]}`)
	contentA := tree(para(`{"type":"pageLink","attrs":{"pageId":"`+pageB+`","text":"B"}}`),
		para(`{"type":"sectionLink","attrs":{"pageId":"`+pageB+`","blockId":"`+heading+`","text":"Setup"}}`),
		para(`{"type":"pageLink","attrs":{"pageId":"`+gone+`","text":"gone"}}`))
	desc := tree(para(`{"type":"pageLink","attrs":{"pageId":"` + pageA + `","text":"A"}}`))
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO org (org_id, name, created_by, created_at) VALUES (?, 'Acme', 'r', ?)`, []any{orgID, at}},
		{`INSERT INTO workspace (org_id, workspace_id, name, created_by, created_at) VALUES (?, ?, 'Acme', 'r', ?)`, []any{orgID, ws, at}},
		{`INSERT INTO kb (org_id, kb_id, workspace_id, created_at) VALUES (?, ?, ?, ?)`, []any{orgID, kbID, ws, at}},
		{`INSERT INTO folder (org_id, folder_id, kb_id, workspace_id, parent_id, name, name_fold, is_home, created_by, created_at, updated_at)
		  VALUES (?, ?, ?, ?, NULL, 'Home', 'home', 1, 'r', ?, ?)`, []any{orgID, home, kbID, ws, at, at}},
		{`INSERT INTO page (org_id, page_id, workspace_id, folder_id, name, name_fold, revision, content_revision, content, created_by, created_at, updated_at)
		  VALUES (?, ?, ?, ?, 'A', 'a', 1, 1, ?, 'author-a', ?, ?)`, []any{orgID, pageA, ws, home, contentA, at, at}},
		{`INSERT INTO page (org_id, page_id, workspace_id, folder_id, name, name_fold, revision, content_revision, content, created_by, created_at, updated_at)
		  VALUES (?, ?, ?, ?, 'B', 'b', 1, 1, ?, 'r', ?, ?)`, []any{orgID, pageB, ws, home, contentB, at, at}},
		{`INSERT INTO project (org_id, project_id, workspace_id, name, key_prefix, created_by, created_at, updated_at)
		  VALUES (?, ?, ?, 'Build', 'BLD', 'r', ?, ?)`, []any{orgID, project, ws, at, at}},
		{`INSERT INTO status (org_id, status_id, project_id, name, category, rank) VALUES (?, ?, ?, 'Todo', 'unstarted', 'a0')`, []any{orgID, status, project}},
		{`INSERT INTO issue_type (org_id, type_id, project_id, name, rank) VALUES (?, ?, ?, 'Task', 'a0')`, []any{orgID, typ, project}},
		{`INSERT INTO issue (org_id, issue_id, project_id, number, title, description, status_id, type_id, created_by, created_at, updated_at)
		  VALUES (?, ?, ?, 1, 'T', ?, ?, ?, 'r', ?, ?)`, []any{orgID, issue, project, desc, status, typ, at, at}},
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
	type row struct{ source, target, heading, by string }
	var rows []row
	err = m.Read(ctx, pipeline.OrgFile(orgID), func(q Querier) error {
		rs, err := q.QueryContext(ctx, `SELECT source_id, target_id, COALESCE(target_block_id, ''), created_by FROM link
			WHERE origin = 'content' ORDER BY source_id, target_block_id`)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var r row
			if err := rs.Scan(&r.source, &r.target, &r.heading, &r.by); err != nil {
				return err
			}
			rows = append(rows, r)
		}
		return rs.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[row]bool{
		{pageA, pageB, "", "author-a"}:      true,
		{pageA, pageB, heading, "author-a"}: true,
		{issue, pageA, "", "r"}:             true,
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %+v", rows)
	}
	for _, r := range rows {
		if !want[r] {
			t.Errorf("unexpected row %+v", r)
		}
	}
}
