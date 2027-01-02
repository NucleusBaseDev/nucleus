package sqlite

import (
	"strings"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// TestDeleteStatusLatencyGuard times deleting a status with 5,000 issues, with
// long descriptions, claims and trashed ones among them, by a person and by an
// agent, whose writes also keep versions. Each issue gets its event, history
// entry and revision.
func TestDeleteStatusLatencyGuard(t *testing.T) {
	if testing.Short() {
		t.Skip("moves 5,000 issues")
	}
	const count = 5000
	agent := access.AgentActor(org.RootUserID, "root", "Claude Code")
	agent.Root = true
	for _, tc := range []struct {
		name  string
		actor access.Actor
		guard time.Duration
	}{{"person", access.RootActor(org.RootUserID), 5 * time.Second}, {"agent", agent, 15 * time.Second}} {
		t.Run(tc.name, func(t *testing.T) {
			o := seedSearchOrg(t, 0, count, 0)
			d := pipeline.New(o.e.m, pipeline.Hooks{Auditor: AuditHook{}, Versions: history.Versions{}, Activity: history.Activity{}, Outbox: NewEventStore(o.e.m)}, nil)
			o.e.d = d
			var project, used, done string
			inOrg(t, o, func(q Querier) {
				row := `SELECT i.project_id, (SELECT status_id FROM status WHERE category = 'unstarted'), (SELECT status_id FROM status WHERE category = 'done') FROM issue i LIMIT 1`
				if err := q.QueryRowContext(t.Context(), row).Scan(&project, &used, &done); err != nil {
					t.Fatal(err)
				}
				for _, stmt := range []string{
					`UPDATE issue SET done_at = NULL, status_id = '` + used + `'`,
					`UPDATE issue SET description = json_object('schemaVersion', 1, 'content', json_array(), 'pad', '` + strings.Repeat("x", 7000) + `')`,
					`INSERT INTO issue_claim (org_id, issue_id, user_id, user_name, actor_kind, client, agent, place, claimed_at, last_write_at)
						SELECT org_id, issue_id, created_by, 'root', 'agent', 'Claude Code', 'm', 'b', created_at, created_at FROM issue WHERE number % 10 = 0`,
					`INSERT INTO trash_unit (org_id, trash_unit_id, root_kind, root_id, trashed_by, actor_label, client, created_at)
						SELECT org_id, 't-' || issue_id, 'issue', issue_id, created_by, 'root', '', created_at FROM issue WHERE number % 10 = 1`,
					`UPDATE issue SET trash_unit_id = 't-' || issue_id WHERE number % 10 = 1`,
				} {
					if _, err := q.ExecContext(t.Context(), stmt); err != nil {
						t.Fatalf("%.60s: %v", stmt, err)
					}
				}
			})

			start := time.Now()
			if _, err := o.e.as(tc.actor, issues.CmdDeleteStatus, map[string]any{"orgId": o.orgID, "projectId": project, "statusId": used, "moveTo": done}); err != nil {
				t.Fatal(err)
			}
			took := time.Since(start)
			t.Logf("%d issues moved by %s in %v (guard %v)", count, tc.name, took, tc.guard)
			if took > tc.guard {
				t.Errorf("took %v, over the %v guard", took, tc.guard)
			}
			inOrg(t, o, func(q Querier) {
				for query, want := range map[string]int{
					`SELECT count(*) FROM issue WHERE status_id = '` + done + `' AND done_at IS NOT NULL AND revision = 1`: count,
					`SELECT count(*) FROM activity WHERE command = 'issues.SetStatus' AND item_kind = 'issue'`:             count,
					`SELECT count(*) FROM activity WHERE command = 'issues.DeleteStatus'`:                                  1,
					`SELECT count(*) FROM issue_claim`: 0,
					`SELECT count(*) FROM live_event WHERE event ->> '$.kind' = 'issue' AND event -> '$.fields' <> json('["status"]')`: 0,
				} {
					var n int
					if err := q.QueryRowContext(t.Context(), query).Scan(&n); err != nil || n != want {
						t.Errorf("%s = %d, %v; want %d", query, n, err, want)
					}
				}
			})
		})
	}
}

// inOrg runs fn in a write transaction on the organization's file.
func inOrg(t *testing.T, o *searchOrg, fn func(q Querier)) {
	t.Helper()
	ptx, err := o.e.m.Begin(t.Context(), pipeline.OrgFile(o.orgID))
	if err != nil {
		t.Fatal(err)
	}
	defer ptx.Rollback()
	fn(ptx.(*tx).sql)
	if err := ptx.Commit(); err != nil {
		t.Fatal(err)
	}
}
