package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// bigTodaySeed spreads the issues of a big organization over the statuses of
// 20 projects and 100 assignees, and gives Today a busy day: a waiting status
// in each project, 200 claims, and 6,000 changes of the last day, more than
// one read takes.
const bigTodaySeed = `
	UPDATE issue SET assignee_id = CASE WHEN number % 100 = 0 THEN ?1 WHEN number % 3 = 0 THEN 'user-' || (number % 99) END,
	    due_date = CASE WHEN number % 7 = 0 THEN printf('2026-%02d-10', number % 12 + 1) END;
	UPDATE status SET waits_for_person = 1 WHERE name = 'Review';
	UPDATE issue SET done_at = updated_at WHERE status_id IN (SELECT status_id FROM status WHERE category = 'done');
	INSERT INTO issue_claim (org_id, issue_id, user_id, user_name, actor_kind, claimed_at, last_write_at)
	SELECT org_id, issue_id, ?1, 'root', 'agent', updated_at, updated_at FROM issue WHERE number % 250 = 0;
	INSERT INTO activity (org_id, activity_id, command_id, command, workspace_id, actor_id, actor_label, actor_kind, client, action,
	                      item_kind, item_id, item_name, project_id, changed_fields, affected, created_at, updated_at)
	SELECT i.org_id, 'a' || i.number, 'c' || i.number, 'issues.SetStatus', p.workspace_id, ?1, 'root', 'agent', 'Claude Code', 'update',
	       'issue', i.issue_id, i.title, i.project_id, '["status"]', json_array(json_object('kind', 'issue', 'id', i.issue_id)), i.updated_at, i.updated_at
	  FROM issue i JOIN project p ON p.project_id = i.project_id WHERE i.number <= 5000;
	INSERT INTO activity (org_id, activity_id, command_id, command, workspace_id, actor_id, actor_label, actor_kind, client, action,
	                      item_kind, item_id, item_name, changed_fields, affected, created_at, updated_at)
	SELECT org_id, 'p' || page_id, 'p' || page_id, 'kb.UpdatePageContent', workspace_id, ?1, 'root', 'agent', 'Claude Code', 'update',
	       'page', page_id, name, '["content"]', json_array(json_object('kind', 'page', 'id', page_id)), updated_at, updated_at
	  FROM page LIMIT 1000`

// TestTodayLatencyGuard times the Today read on the size a big organization
// has. The goal is 100 ms.
func TestTodayLatencyGuard(t *testing.T) {
	if testing.Short() {
		t.Skip("seeds 10,000 pages and 50,000 issues")
	}
	o := seedSearchOrg(t, 10_000, 50_000, 0)
	seedToday(t, o)
	actor := access.RootActor(org.RootUserID)
	is, h := issues.NewReader(NewIssuesStore(o.e.m)), history.NewReader(NewHistoryStore(o.e.m)).As(actor, o.orgID)
	source := issues.TodayHistory{StatusSince: h.StatusSince,
		Changed: func(ctx context.Context, ws string, since time.Time) ([]issues.TodayChange, bool, error) {
			items, partial, err := h.ChangedItems(ctx, ws, since)
			out := make([]issues.TodayChange, len(items))
			for k, it := range items {
				out[k] = issues.TodayChange{ItemKind: it.Item.Kind, ItemID: it.Item.ID, ItemName: it.Name, Last: issues.TodayLastChange{At: it.Last.At}}
			}
			return out, partial, err
		}}
	var took []time.Duration
	var l issues.TodayList
	for range 40 {
		start := time.Now()
		var ok bool
		var err error
		if l, ok, err = is.Today(t.Context(), actor, o.orgID, "", "", 200, source); err != nil || !ok {
			t.Fatal(ok, err)
		}
		took = append(took, time.Since(start))
	}
	slices.Sort(took)
	p50, p95 := took[len(took)/2], took[len(took)*95/100]
	t.Logf("Today of 50,000 issues and 10,000 pages: p50 %v, p95 %v (goal 100 ms, guard 300 ms); due %d, needs you %d, agents at work %d, changed %d",
		p50, p95, l.DueCount, l.NeedsYou.Count, l.AgentsAtWork.Count, l.Changed.Count)
	if !l.Changed.Partial || l.DueCount == 0 || l.NeedsYou.Count == 0 || l.AgentsAtWork.Count == 0 || l.Changed.Count == 0 {
		t.Fatal("a group is empty, or every change was read: the seed no longer measures it")
	}
	if p95 > 300*time.Millisecond {
		t.Fatalf("p95 %v over the 300 ms guard", p95)
	}
}

func seedToday(t *testing.T, o *searchOrg) {
	t.Helper()
	var first string
	ptx, err := o.e.m.Begin(t.Context(), pipeline.OrgFile(o.orgID))
	if err != nil {
		t.Fatal(err)
	}
	if err := ptx.(*tx).sql.QueryRowContext(t.Context(), `SELECT workspace_id FROM workspace`).Scan(&first); err != nil {
		t.Fatal(err)
	}
	if err := ptx.Rollback(); err != nil {
		t.Fatal(err)
	}
	for k := range 19 {
		o.e.run(issues.CmdCreateProject, map[string]any{"orgId": o.orgID, "projectId": newID(), "workspaceId": first, "name": fmt.Sprint("Project ", k), "keyPrefix": fmt.Sprintf("P%c", 'A'+k)})
	}
	if ptx, err = o.e.m.Begin(t.Context(), pipeline.OrgFile(o.orgID)); err != nil {
		t.Fatal(err)
	}
	defer ptx.Rollback()
	q := ptx.(*tx).sql
	projects, err := queryRows(t.Context(), q, scanText, `SELECT project_id FROM project`)
	if err != nil {
		t.Fatal(err)
	}
	for k, p := range projects {
		statuses, err := queryRows(t.Context(), q, scanText, `SELECT status_id FROM status WHERE project_id = ? ORDER BY rank`, p)
		if err != nil {
			t.Fatal(err)
		}
		// One issue in 50 waits; the rest are spread over the other statuses.
		ids, _ := json.Marshal(statuses)
		if _, err := q.ExecContext(t.Context(), `UPDATE issue SET project_id = ?1,
			status_id = (SELECT j.value FROM json_each(?2) j JOIN status s ON s.status_id = j.value WHERE s.name <> 'Review' ORDER BY (j.key + issue.number / 20) % 7 LIMIT 1),
			type_id = (SELECT type_id FROM issue_type WHERE project_id = ?1 LIMIT 1) WHERE number % 20 = ?3`, p, string(ids), k); err != nil {
			t.Fatal(err)
		}
		if _, err := q.ExecContext(t.Context(), `UPDATE issue SET status_id = (SELECT status_id FROM status WHERE project_id = ?1 AND name = 'Review')
			WHERE project_id = ?1 AND number / 20 % 50 = 0`, p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := q.ExecContext(t.Context(), bigTodaySeed, org.RootUserID); err != nil {
		t.Fatal(err)
	}
	if err := ptx.Commit(); err != nil {
		t.Fatal(err)
	}
}
