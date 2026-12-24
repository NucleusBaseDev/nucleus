package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Issues stored before ranks existed start newest first in each project,
// trashed ones included, with ranks new issues and moves can build on.
func TestIssueRankMigration(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", dsn(filepath.Join(t.TempDir(), "org.db"), Options{}.withDefaults(), false))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := migrateTo(ctx, db, pipeline.FileOrg, 21); err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`INSERT INTO org (org_id, name, created_by, created_at) VALUES ('o', 'Org', 'u', 'a')`,
		`INSERT INTO workspace (org_id, workspace_id, name, created_by, created_at) VALUES ('o', 'w', 'Workspace', 'u', 'a')`,
	}
	for _, p := range []string{"p", "q"} {
		stmts = append(stmts,
			fmt.Sprintf(`INSERT INTO project (org_id, project_id, workspace_id, name, key_prefix, created_by, created_at, updated_at) VALUES ('o', '%s', 'w', 'P', '%[1]s', 'u', 'a', 'a')`, p),
			fmt.Sprintf(`INSERT INTO status (org_id, status_id, project_id, name, category, rank) VALUES ('o', 's%s', '%[1]s', 'Todo', 'unstarted', 'a')`, p),
			fmt.Sprintf(`INSERT INTO issue_type (org_id, type_id, project_id, name, rank) VALUES ('o', 't%s', '%[1]s', 'Task', 'a')`, p))
		for _, n := range []int{2, 10, 1, 9} {
			stmts = append(stmts, fmt.Sprintf(`INSERT INTO issue (org_id, issue_id, project_id, number, title, description, status_id, type_id, created_by, created_at, updated_at, trash_unit_id)
				VALUES ('o', '%s%d', '%[1]s', %[2]d, 'x', '{}', 's%[1]s', 't%[1]s', 'u', 'a', 'a', CASE %[2]d WHEN 9 THEN 'unit' END)`, p, n))
		}
	}
	for _, q := range stmts {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrate(ctx, db, pipeline.FileOrg); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"p", "q"} {
		var got string
		if err := db.QueryRowContext(ctx, `SELECT group_concat(issue_id || '=' || rank, ' ' ORDER BY rank) FROM issue WHERE project_id = ?`, p).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if want := strings.ReplaceAll("P10=499999999990 P9=499999999991 P2=499999999998 P1=499999999999", "P", p); got != want {
			t.Fatalf("ranks = %s, want %s", got, want)
		}
	}
}

// A trashed issue still marks its place for a move next to it, and comes back
// there; one deleted for good leaves the place to the other neighbour.
func TestReorderAroundTrash(t *testing.T) {
	e := newTrashEnv(t)
	orgID, project := newID(), newID()
	var created org.CreateOrgResult
	if err := json.Unmarshal(e.run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Acme"}), &created); err != nil {
		t.Fatal(err)
	}
	ws := created.Workspaces[0].ID
	e.run(issues.CmdCreateProject, map[string]any{"orgId": orgID, "projectId": project, "workspaceId": ws, "name": "Build", "keyPrefix": "BLD"})
	ids := map[string]string{}
	for _, title := range []string{"d", "c", "b", "a"} {
		ids[title] = newID()
		e.run(issues.CmdCreateIssue, map[string]any{"orgId": orgID, "issueId": ids[title], "projectId": project, "title": title})
	}
	order := func(want string) {
		t.Helper()
		is, _, err := NewIssuesStore(e.m).Issues(e.ctx, orgID, project, issues.IssueFilter{Sort: issues.SortManual}, 10)
		if err != nil {
			t.Fatal(err)
		}
		var titles []string
		for _, i := range is {
			titles = append(titles, i.Title)
		}
		if got := strings.Join(titles, " "); got != want {
			t.Fatalf("order = %s, want %s", got, want)
		}
	}
	trash := func(title string) map[string]any {
		t.Helper()
		p := map[string]any{"orgId": orgID, "itemKind": "issue", "itemId": ids[title]}
		var unit history.Trashed
		if err := json.Unmarshal(e.run(history.CmdTrashItem, p), &unit); err != nil {
			t.Fatal(err)
		}
		p["trashUnitId"], p["workspaceId"] = unit.TrashUnitID, ws
		return p
	}
	reorder := func(title, after, before string) {
		t.Helper()
		e.run(issues.CmdReorder, map[string]any{"orgId": orgID, "issueId": ids[title], "after": ids[after], "before": ids[before]})
	}

	unit := trash("b")
	order("a c d")
	reorder("d", "b", "")
	order("a d c")
	e.run(history.CmdRestoreWorkspaceItem, unit)
	order("a b d c")

	e.run(history.CmdPurgeWorkspaceItem, trash("b"))
	reorder("c", "b", "a")
	order("c a d")
}

// The list sorted by hand reads the project's rank index in order: no sort.
func TestManualSortUsesItsIndex(t *testing.T) {
	ctx := context.Background()
	m := open(t, Options{})
	orgID := newID()
	if err := m.CreateOrgFile(ctx, orgID); err != nil {
		t.Fatal(err)
	}
	err := m.Read(ctx, pipeline.OrgFile(orgID), func(q Querier) error {
		f := issues.IssueFilter{Sort: issues.SortManual}
		where, args := issueWhere(orgID, "p", f)
		rows, err := q.QueryContext(ctx, `EXPLAIN QUERY PLAN SELECT i.issue_id `+issueFrom+` WHERE `+where+` ORDER BY `+sortKey(f)+` ASC, i.number DESC LIMIT 10`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		var plan []string
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				return err
			}
			plan = append(plan, detail)
		}
		if all := strings.Join(plan, "\n"); !strings.Contains(all, "issue_project_rank") || strings.Contains(all, "TEMP B-TREE") {
			t.Errorf("plan:\n%s", all)
		}
		return rows.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
}
