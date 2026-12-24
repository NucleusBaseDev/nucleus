package issues

import (
	"bytes"
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// RevisionPort counts an item's writes.
type RevisionPort interface {
	// Bump increments revision (and content_revision when content is true)
	// and sets updated_at.
	Bump(ctx context.Context, kind, id string, content bool, at time.Time) error
}

// ---- revision steps ---------------------------------------------------------

// revisions are the pipeline's AD-10 steps for projects and issues.
type revisions struct{}

func (revisions) CheckContent(ctx context.Context, tx pipeline.Tx, cmd pipeline.Command, item pipeline.ItemRef, base int64) error {
	if item.Kind != KindIssue {
		return pipeline.Errorf(pipeline.CodeValidation, "%s has no content", item.Kind)
	}
	if err := shared.CheckID("issueId", item.ID); err != nil {
		return err
	}
	content, rev, ok, err := port(tx).Description(ctx, item.ID)
	if err != nil {
		return err
	}
	if !ok {
		return shared.NotFound(KindIssue)
	}
	if rev != base {
		// This write's tree is already the issue's (a retry whose first
		// answer was lost): not stale, and the handler then bumps nothing.
		// A Markdown write is never recognized this way: its base must match.
		if w, ok := cmd.(*UpdateDescriptionSection); ok {
			details, err := shared.SectionDetails(content, rev, w.Section)
			if err != nil {
				return err
			}
			return pipeline.Errorf(pipeline.CodeStaleRevision, "issue description is at revision %d, not %d", rev, base).
				WithDetails(details)
		}
		u, isUpdate := cmd.(*UpdateDescription)
		if isUpdate && u.Markdown == nil && !shared.Absent(u.Content) {
			if mine, err := u.json.Canonical(u.Content); err == nil && bytes.Equal(mine, content) {
				return nil
			}
		}
		details := map[string]any{"contentRevision": rev, "content": content}
		if isUpdate && u.Markdown != nil {
			md, err := shared.ToMarkdown(content)
			if err != nil {
				return err
			}
			details = map[string]any{"contentRevision": rev, "markdown": md}
		}
		return pipeline.Errorf(pipeline.CodeStaleRevision, "issue description is at revision %d, not %d", rev, base).
			WithDetails(details)
	}
	return nil
}

func (revisions) Bump(ctx context.Context, tx pipeline.Tx, item pipeline.ItemRef, content bool) error {
	return port(tx).Bump(ctx, item.Kind, item.ID, content && item.Kind == KindIssue, now())
}
