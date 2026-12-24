package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/search"
)

// searchOrg is an organization seeded straight into its file for search
// timing: pages and issues with titles and text blocks made of a fixed
// vocabulary, indexed as the derived step would index them.
type searchOrg struct {
	e     *trashEnv
	orgID string
}

// vocabulary is 3000 made-up words; a few are frequent, most rare.
func vocabulary() []string {
	syll := []string{"ka", "lo", "mi", "ne", "ru", "sa", "to", "vi", "ze", "po", "da", "fe", "gu", "ho", "ji"}
	var out []string
	for _, a := range syll {
		for _, b := range syll {
			for _, c := range syll[:14] {
				out = append(out, a+b+c)
			}
		}
	}
	return out[:3000]
}

func seedSearchOrg(tb testing.TB, pages, issueCount, blocks int) *searchOrg {
	tb.Helper()
	t, ok := tb.(*testing.T)
	var e *trashEnv
	if ok {
		e = newTrashEnv(t)
	} else {
		ctx := context.Background()
		m, err := Open(ctx, tb.TempDir(), Options{})
		if err != nil {
			tb.Fatal(err)
		}
		tb.Cleanup(func() { _ = m.Close() })
		d := pipeline.New(m, pipeline.Hooks{}, nil)
		e = &trashEnv{ctx: ctx, m: m, d: d, root: access.RootActor(org.RootUserID)}
	}
	orgID := newID()
	run := func(name string, payload map[string]any) json.RawMessage {
		raw, err := e.as(e.root, name, payload)
		if err != nil {
			tb.Fatalf("%s: %v", name, err)
		}
		return raw
	}
	var created org.CreateOrgResult
	_ = json.Unmarshal(run(org.CmdCreateOrg, map[string]any{"orgId": orgID, "name": "Big"}), &created)
	ws, folder := created.Workspaces[0].ID, created.Workspaces[0].HomeFolderID
	project := newID()
	run(issues.CmdCreateProject, map[string]any{"orgId": orgID, "projectId": project, "workspaceId": ws, "name": "Core", "keyPrefix": "CORE"})

	words := vocabulary()
	rng := rand.New(rand.NewPCG(1, 2))
	// Zipf-like: a few words are common, most rare.
	zipf := rand.NewZipf(rng, 1.1, 1, uint64(len(words)-1))
	sentence := func(n int) string {
		w := make([]string, n)
		for i := range w {
			w[i] = words[zipf.Uint64()]
		}
		return strings.Join(w, " ")
	}
	ctx := context.Background()
	ptx, err := e.m.Begin(ctx, pipeline.OrgFile(orgID))
	if err != nil {
		tb.Fatal(err)
	}
	defer ptx.Rollback()
	q := ptx.(*tx).sql
	var status, typ string
	if err := q.QueryRowContext(ctx, `SELECT s.status_id, t.type_id FROM status s JOIN issue_type t ON t.project_id = s.project_id
		WHERE s.project_id = ? LIMIT 1`, project).Scan(&status, &typ); err != nil {
		tb.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	exec := func(query string, args ...any) {
		if _, err := q.ExecContext(ctx, query, args...); err != nil {
			tb.Fatal(err)
		}
	}
	index := func(kind, id, title string) {
		exec(`INSERT INTO search_block (org_id, item_kind, item_id, block_id, title) VALUES (?, ?, ?, '', ?)`, orgID, kind, id, title)
		for range blocks {
			exec(`INSERT INTO search_block (org_id, item_kind, item_id, block_id, body) VALUES (?, ?, ?, ?, ?)`,
				orgID, kind, id, newID(), sentence(14))
		}
	}
	const empty = `{"schemaVersion":1,"content":[]}`
	for i := range pages {
		id, name := newID(), fmt.Sprintf("%s %d", sentence(3), i)
		exec(`INSERT INTO page (org_id, page_id, workspace_id, folder_id, name, name_fold, content, created_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, orgID, id, ws, folder, name, strings.ToLower(name), empty, org.RootUserID, now, now)
		index(search.KindPage, id, name)
	}
	for i := range issueCount {
		id, title := newID(), sentence(5)
		exec(`INSERT INTO issue (org_id, issue_id, project_id, number, title, description, status_id, type_id, created_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, orgID, id, project, i+1, title, empty, status, typ, org.RootUserID, now, now)
		index(search.KindIssue, id, title)
	}
	exec(`UPDATE project SET next_number = ? WHERE project_id = ?`, issueCount+1, project)
	if err := ptx.Commit(); err != nil {
		tb.Fatal(err)
	}
	return &searchOrg{e: e, orgID: orgID}
}

// searchShapes are the query shapes timed: a two-letter prefix (the
// broadest typing step), the commonest word, two words with the last half
// typed, a rare word, an issue key, pages only, and three words.
func searchShapes() []search.Input {
	words := vocabulary()
	return []search.Input{
		{Q: words[0][:2]}, {Q: words[0]}, {Q: words[0] + " " + words[5][:3]}, {Q: words[2500]},
		{Q: "core-1234"}, {Q: words[1], Kind: search.KindPage}, {Q: words[3] + " " + words[7] + " " + words[11]},
	}
}

// searchTimings runs each query shape reps times and returns the
// durations by shape, each sorted.
func (o *searchOrg) searchTimings(tb testing.TB, reps int) [][]time.Duration {
	r := search.NewReader(NewSearchStore(o.e.m))
	shapes := searchShapes()
	out := make([][]time.Duration, len(shapes))
	for range reps {
		for i, in := range shapes {
			start := time.Now()
			if _, err := r.Search(context.Background(), o.e.root, o.orgID, in); err != nil {
				tb.Fatal(err)
			}
			out[i] = append(out[i], time.Since(start))
		}
	}
	for _, d := range out {
		slices.Sort(d)
	}
	return out
}

// all flattens timings by shape into one sorted list.
func all(by [][]time.Duration) []time.Duration {
	out := slices.Concat(by...)
	slices.Sort(out)
	return out
}

func pct(d []time.Duration, p int) time.Duration { return d[(len(d)-1)*p/100] }

// NFR-4 coarse guard (AD-26): search in a typical organization (1,000 pages
// and 5,000 issues) stays well inside its 100 ms target on any runner.
// The reference measurement is BenchmarkSearchBigOrg on the reference host.
func TestSearchLatencyGuard(t *testing.T) {
	if testing.Short() {
		t.Skip("seeds 6,000 items")
	}
	o := seedSearchOrg(t, 1000, 5000, 3)
	d := all(o.searchTimings(t, 5))
	t.Logf("search, typical org: p50 %v, p95 %v over %d searches (goal p95 ≤ 100 ms, guard 300 ms)", pct(d, 50), pct(d, 95), len(d))
	if pct(d, 95) > 300*time.Millisecond {
		t.Fatalf("p95 %v over the 300 ms guard", pct(d, 95))
	}
}

// BenchmarkSearchBigOrg times search in a big organization (NFR-1: about
// 10,000 pages and 50,000 issues; NFR-4: under 500 ms). Run it with
// go test -run x -bench SearchBigOrg ./internal/store/sqlite.
func BenchmarkSearchBigOrg(b *testing.B) {
	o := seedSearchOrg(b, 10000, 50000, 3)
	b.ResetTimer()
	by := make([][]time.Duration, len(searchShapes()))
	for b.Loop() {
		for i, d := range o.searchTimings(b, 1) {
			by[i] = append(by[i], d...)
		}
	}
	for i, in := range searchShapes() {
		slices.Sort(by[i])
		b.Logf("%-24q kind %-5s p50 %v", in.Q, in.Kind, pct(by[i], 50))
	}
	d := all(by)
	b.ReportMetric(float64(pct(d, 50).Microseconds())/1000, "p50-ms")
	b.ReportMetric(float64(pct(d, 95).Microseconds())/1000, "p95-ms")
}
