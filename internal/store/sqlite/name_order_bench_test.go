package sqlite

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// BenchmarkListNames times the lists of folder and page names in a big
// organization (NFR-1: about 10,000 pages), all of them in one folder, which
// is the worst case: the index can't serve the order. Run it with
// go test -run x -bench ListNames ./internal/store/sqlite.
func BenchmarkListNames(b *testing.B) {
	const pages = 10_000
	ctx := context.Background()
	o := seedSearchOrg(b, pages, 0, 1)
	s := NewKBStore(o.e.m)
	var ws, home string
	f, err := o.e.m.acquire(ctx, pipeline.OrgFile(o.orgID), false)
	if err != nil {
		b.Fatal(err)
	}
	if err := f.reader.QueryRowContext(ctx, `SELECT workspace_id, folder_id FROM folder WHERE is_home = 1`).Scan(&ws, &home); err != nil {
		b.Fatal(err)
	}
	o.e.m.release(f)
	// Each page holds 20 KB, so a read that needs its content shows.
	w, err := o.e.m.acquire(ctx, pipeline.OrgFile(o.orgID), false)
	if err != nil {
		b.Fatal(err)
	}
	_, err = w.writer.ExecContext(ctx, `UPDATE page SET content = '{"schemaVersion":1,"content":[],"pad":"' || hex(zeroblob(10000)) || '"}'`)
	o.e.m.release(w)
	if err != nil {
		b.Fatal(err)
	}
	all, err := s.ChildPages(ctx, o.orgID, home, "", pages, false)
	if err != nil || len(all) != pages {
		b.Fatalf("pages = %d, %v", len(all), err)
	}
	for name, read := range map[string]func() (int, error){
		"first 51": func() (int, error) {
			p, err := s.ChildPages(ctx, o.orgID, home, "", 51, false)
			return len(p), err
		},
		"51 from the middle": func() (int, error) {
			p, err := s.ChildPages(ctx, o.orgID, home, all[pages/2].ID, 51, false)
			return len(p), err
		},
		"tree": func() (int, error) {
			_, p, err := s.Tree(ctx, o.orgID, ws)
			return len(p), err
		},
		"link picker": func() (int, error) {
			p, err := NewLinksStore(o.e.m).Pages(ctx, o.orgID, nil)
			return len(p), err
		},
	} {
		b.Run(name, func(b *testing.B) {
			var took []time.Duration
			for b.Loop() {
				start := time.Now()
				if n, err := read(); err != nil || n < 51 {
					b.Fatalf("read %d rows, %v", n, err)
				}
				took = append(took, time.Since(start))
			}
			slices.Sort(took)
			b.ReportMetric(float64(pct(took, 50).Microseconds())/1000, "p50-ms")
			b.ReportMetric(float64(pct(took, 95).Microseconds())/1000, "p95-ms")
		})
	}
}
