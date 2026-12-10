package issues

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func init() { pipeline.RegisterTrashable(KindIssue, issueTrash{}) }

// issueTrash stamps one issue into a trash unit (AD-28). Issues have no
// sub-issues yet, so subIssues ("trash" or "detach") changes nothing.
type issueTrash struct{}

func (issueTrash) Stamp(ctx context.Context, tx pipeline.Tx, r pipeline.TrashRequest) (pipeline.Trashed, error) {
	p := port(tx)
	_, ok, err := p.Issue(ctx, r.ID)
	if err != nil {
		return pipeline.Trashed{}, err
	}
	if !ok {
		return pipeline.Trashed{}, notFound(KindIssue)
	}
	if err := p.StampTrash(ctx, r.ID, r.UnitID); err != nil {
		return pipeline.Trashed{}, err
	}
	return pipeline.Trashed{Items: []pipeline.ItemRef{{Kind: KindIssue, ID: r.ID}}}, nil
}
