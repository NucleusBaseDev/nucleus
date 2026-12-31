package issues

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

func init() {
	pipeline.RegisterTrashable(KindIssue, issueTrash{})
	pipeline.RegisterTrashable(KindProject, projectTrash{})
}

// TrashPort marks rows as part of a trash unit.
type TrashPort interface {
	// StampTrash sets trash_unit_id on the issue.
	StampTrash(ctx context.Context, id, unitID string) error
	// StampProjectTrash sets trash_unit_id on the live project; its issues
	// are hidden through the project.
	StampProjectTrash(ctx context.Context, id, unitID string) error
}

// issueTrash stamps an issue into a trash unit (AD-28). An issue with live
// sub-issues needs subIssues: "trash" stamps every descendant into the
// unit, "detach" clears each direct sub-issue's parent in the same command
// and trashes the issue alone. An actor below Admin must have created the
// issue, and with "trash" every descendant too (AD-4, created_by).
type issueTrash struct{}

func (issueTrash) Stamp(ctx context.Context, tx pipeline.Tx, r pipeline.TrashRequest) (pipeline.Trashed, error) {
	p := port(tx)
	root, ok, err := p.Issue(ctx, r.ID)
	if err != nil {
		return pipeline.Trashed{}, err
	}
	if !ok {
		return pipeline.Trashed{}, shared.NotFound(KindIssue)
	}
	target := access.Target{Kind: KindIssue, ID: r.ID, OrgID: tx.File().OrgID}
	if !access.AdminOrOwner(r.Actor, target, root.CreatedBy) {
		return pipeline.Trashed{}, pipeline.Errorf(pipeline.CodeForbidden, "only the issue's creator or an Admin may move it to the trash").
			WithDetails(map[string]any{"reason": "created_by"})
	}
	children, err := p.LiveChildren(ctx, r.ID)
	if err != nil {
		return pipeline.Trashed{}, err
	}
	out := pipeline.Trashed{Items: []pipeline.ItemRef{{Kind: KindIssue, ID: r.ID}}}
	if len(children) > 0 {
		switch r.SubIssues {
		case "detach":
			vk, _ := pipeline.Versioned(KindIssue)
			for _, ch := range children {
				// The state before the parent is cleared: history keeps it as a version.
				before, _, err := vk.Snapshot(ctx, tx, ch.ID)
				if err != nil {
					return pipeline.Trashed{}, err
				}
				if err := p.SetParent(ctx, ch.ID, ""); err != nil {
					return pipeline.Trashed{}, err
				}
				out.Changed = append(out.Changed, pipeline.ItemRef{Kind: KindIssue, ID: ch.ID})
				out.ChangedBefore = append(out.ChangedBefore, before)
				out.ChangedValues = append(out.ChangedValues, pipeline.NewFieldChange("parent", issueValue(root), nil))
			}
		case "trash":
			all, err := p.Descendants(ctx, r.ID)
			if err != nil {
				return pipeline.Trashed{}, err
			}
			// Every descendant is in the issue's project, so its role covers them.
			for _, d := range all {
				if !access.AdminOrOwner(r.Actor, target, d.CreatedBy) {
					return pipeline.Trashed{}, pipeline.Errorf(pipeline.CodeForbidden,
						"%s was created by someone else: only an Admin may trash it with its parent", d.Key).
						WithDetails(map[string]any{"reason": "sub_issues"})
				}
			}
			for _, d := range all {
				if err := p.StampTrash(ctx, d.ID, r.UnitID); err != nil {
					return pipeline.Trashed{}, err
				}
				out.Items = append(out.Items, pipeline.ItemRef{Kind: KindIssue, ID: d.ID})
			}
		default:
			return pipeline.Trashed{}, shared.Invalid("sub_issues",
				"this issue has %d sub-issues: give subIssues trash (they go too) or detach (they stay, without a parent)", len(children)).
				WithDetails(map[string]any{"reason": "sub_issues", "count": len(children)})
		}
	}
	if err := p.StampTrash(ctx, r.ID, r.UnitID); err != nil {
		return pipeline.Trashed{}, err
	}
	return out, nil
}

// projectTrash stamps a project into a trash unit (FR-20). Only the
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
		return pipeline.Trashed{}, shared.NotFound(KindProject)
	}
	if err := p.StampProjectTrash(ctx, r.ID, r.UnitID); err != nil {
		return pipeline.Trashed{}, err
	}
	return pipeline.Trashed{Items: []pipeline.ItemRef{{Kind: KindProject, ID: r.ID}}, ParentID: pr.WorkspaceID}, nil
}
