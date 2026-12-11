package issues

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func init() {
	pipeline.RegisterTrashable(KindIssue, issueTrash{})
	pipeline.RegisterTrashable(KindProject, projectTrash{})
}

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

// projectTrash stamps a project into a trash unit (FR-20, BEN-39). Only the
// project row is stamped: its issues, statuses, types and labels are hidden
// through it and come back with it. Its parent is its workspace.
type projectTrash struct{}

func (projectTrash) Stamp(ctx context.Context, tx pipeline.Tx, r pipeline.TrashRequest) (pipeline.Trashed, error) {
	p := port(tx)
	pr, ok, err := p.Project(ctx, r.ID)
	if err != nil {
		return pipeline.Trashed{}, err
	}
	if !ok {
		return pipeline.Trashed{}, notFound(KindProject)
	}
	if err := p.StampProjectTrash(ctx, r.ID, r.UnitID); err != nil {
		return pipeline.Trashed{}, err
	}
	return pipeline.Trashed{Items: []pipeline.ItemRef{{Kind: KindProject, ID: r.ID}}, ParentID: pr.WorkspaceID}, nil
}
