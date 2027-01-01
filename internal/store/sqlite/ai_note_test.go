package sqlite

import (
	"context"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Opening an AI page reads its activity by index, newest first: no sort.
func TestAINoteUsesTheItemIndex(t *testing.T) {
	ctx := context.Background()
	m := open(t, Options{})
	orgID := newID()
	if err := m.CreateOrgFile(ctx, orgID); err != nil {
		t.Fatal(err)
	}
	err := m.Read(ctx, pipeline.OrgFile(orgID), func(q Querier) error {
		plan, err := queryRows(ctx, q, func(row scanner) (string, error) {
			var id, parent, unused int
			var detail string
			err := row.Scan(&id, &parent, &unused, &detail)
			return detail, err
		}, `EXPLAIN QUERY PLAN `+aiNoteSQL, aiNoteArgs(orgID, pipeline.ItemRef{Kind: kb.KindFolder, ID: newID()}, newID())...)
		if err != nil {
			return err
		}
		all := strings.Join(plan, "\n")
		if strings.Count(all, "SEARCH activity USING INDEX activity_item (item_id=?)") != 2 || strings.Contains(all, "TEMP B-TREE") || strings.Contains(all, "SCAN activity") {
			t.Errorf("plan:\n%s", all)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
