package history

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// withhold hides, in place, each recorded value that names an item the viewer
// can't open now: one in a container they can't read, in the trash, or gone.
// It looks up all of a page's items in one query, and none when no value names
// an item.
func (r *Reader) withhold(ctx context.Context, a access.Actor, orgID string, rows [][]pipeline.FieldChange, m *accessMemo) error {
	var named []*pipeline.FieldValue
	var refs []pipeline.ItemRef
	for _, changes := range rows {
		for _, c := range changes {
			for _, v := range []*pipeline.FieldValue{c.From, c.To} {
				if v != nil && v.Kind != "" && !v.Withheld {
					named = append(named, v)
					refs = append(refs, pipeline.ItemRef{Kind: v.Kind, ID: v.ID})
				}
			}
		}
	}
	if len(refs) == 0 {
		return nil
	}
	live, err := r.store.LiveItems(ctx, orgID, refs)
	if err != nil {
		return err
	}
	for k, v := range named {
		if it, ok := live[refs[k]]; !ok || !m.canRead(a, orgID, it.Container.Kind, it.Container.ID) {
			*v = pipeline.FieldValue{Kind: v.Kind, Withheld: true}
		}
	}
	return nil
}
