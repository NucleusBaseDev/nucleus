package sqlite

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// TestDoneSinceLatencyGuard times the count of what was done this week in one
// project of 50,000 issues, 100 assignees and long descriptions: with few
// issues done lately, and with all of them.
func TestDoneSinceLatencyGuard(t *testing.T) {
	if testing.Short() {
		t.Skip("seeds 50,000 issues")
	}
	o := seedSearchOrg(t, 0, 50_000, 0)
	s := NewIssuesStore(o.e.m)
	var project string
	exec := func(query string, args ...any) {
		t.Helper()
		ptx, err := o.e.m.Begin(t.Context(), pipeline.OrgFile(o.orgID))
		if err != nil {
			t.Fatal(err)
		}
		defer ptx.Rollback()
		q := ptx.(*tx).sql
		if _, err := q.ExecContext(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
		if err := q.QueryRowContext(t.Context(), `SELECT project_id FROM project`).Scan(&project); err != nil {
			t.Fatal(err)
		}
		if err := ptx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	old, recent := fmtTime(now.AddDate(0, -2, 0)), fmtTime(now.Add(-time.Hour))
	exec(`UPDATE issue SET description = json_object('schemaVersion', 1, 'content', json_array(), 'pad', ?),
		assignee_id = CASE WHEN number % 3 = 0 THEN 'user-' || (number % 99) WHEN number % 3 = 1 THEN ? END,
		status_id = (SELECT status_id FROM status WHERE category = 'done' LIMIT 1),
		done_at = CASE WHEN number % 200 = 0 THEN ? ELSE ? END`, strings.Repeat("x", 7000), org.RootUserID, recent, old)
	for _, c := range []struct {
		name  string
		want  int64
		guard time.Duration
	}{{"250 done this week", 250, 150 * time.Millisecond}, {"all done this week", 50_000, 400 * time.Millisecond}} {
		if c.want == 50_000 {
			exec(`UPDATE issue SET done_at = ?`, recent)
		}
		var took []time.Duration
		for range 21 {
			start := time.Now()
			n, err := s.DoneSince(t.Context(), o.orgID, project, now.AddDate(0, 0, -7))
			took = append(took, time.Since(start))
			if err != nil || n != c.want {
				t.Fatalf("%s: counted %d, %v", c.name, n, err)
			}
		}
		slices.Sort(took)
		t.Logf("%s, of 50,000: median %v, slowest %v (guard %v)", c.name, took[10], took[20], c.guard)
		if took[10] > c.guard {
			t.Errorf("%s: median %v over the %v guard", c.name, took[10], c.guard)
		}
	}
}
