package sqlite

import (
	"context"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// The order of names is for queries only. A table or an index that used it
// would make the file unreadable for the sqlite3 tool and an older Nucleus.
func TestNameOrderStaysOutOfTheSchema(t *testing.T) {
	ctx := context.Background()
	m := open(t, Options{})
	orgID := newID()
	if err := m.CreateOrgFile(ctx, orgID); err != nil {
		t.Fatal(err)
	}
	f, err := m.acquire(ctx, pipeline.OrgFile(orgID), false)
	if err != nil {
		t.Fatal(err)
	}
	defer m.release(f)
	var all, using int
	if err := f.reader.QueryRowContext(ctx,
		`SELECT count(*), count(*) FILTER (WHERE sql LIKE '%nucleus_name%') FROM sqlite_schema`).Scan(&all, &using); err != nil {
		t.Fatal(err)
	}
	if all == 0 || using != 0 {
		t.Fatalf("%d of %d schema objects use the order of names", using, all)
	}
}
