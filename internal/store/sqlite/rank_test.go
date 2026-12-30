package sqlite

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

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
		plan, err := queryRows(ctx, q, func(row scanner) (string, error) {
			var id, parent, unused int
			var detail string
			err := row.Scan(&id, &parent, &unused, &detail)
			return detail, err
		}, `EXPLAIN QUERY PLAN SELECT i.issue_id `+issueFrom+` WHERE `+where+` ORDER BY `+sortKey(f)+` ASC, i.number DESC LIMIT 10`, args...)
		if err != nil {
			return err
		}
		if all := strings.Join(plan, "\n"); !strings.Contains(all, "issue_project_rank") || strings.Contains(all, "TEMP B-TREE") {
			t.Errorf("plan:\n%s", all)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
