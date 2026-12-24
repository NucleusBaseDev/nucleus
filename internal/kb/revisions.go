package kb

import (
	"bytes"
	"context"
	"encoding/json"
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

// markdownWrite is implemented by a content write whose caller reads
// Markdown: its `stale_revision` carries the latest Markdown, not the tree.
type markdownWrite interface{ readsMarkdown() bool }

// sectionWrite is implemented by a section write: its `stale_revision`
// carries only the section it names, at its latest.
type sectionWrite interface{ sectionRef() string }

// ---- revision steps ---------------------------------------------------------

// revisions are the pipeline's AD-10 steps for folders and pages.
type revisions struct{}

func (revisions) CheckContent(ctx context.Context, tx pipeline.Tx, cmd pipeline.Command, item pipeline.ItemRef, base int64) error {
	if item.Kind != KindPage {
		return pipeline.Errorf(pipeline.CodeValidation, "%s has no content", item.Kind)
	}
	if err := shared.CheckID("pageId", item.ID); err != nil {
		return err
	}
	content, rev, ok, err := port(tx).PageContent(ctx, item.ID)
	if err != nil {
		return err
	}
	if !ok {
		return shared.NotFound(KindPage)
	}
	if rev == base || sameTree(cmd, content) {
		return nil
	}
	details, err := staleDetails(cmd, content, rev)
	if err != nil {
		return err
	}
	return pipeline.Errorf(pipeline.CodeStaleRevision, "page content is at revision %d, not %d", rev, base).
		WithDetails(details)
}

// sameTree reports whether this write's tree is already the page's (a retry
// whose first answer was lost, or another tab saving the same tree): not
// stale, and the handler then bumps nothing. A Markdown write is never
// recognized this way: its base must match.
func sameTree(cmd pipeline.Command, content json.RawMessage) bool {
	u, ok := cmd.(*UpdatePageContent)
	if !ok || u.Markdown != nil || shared.Absent(u.Content) {
		return false
	}
	mine, err := u.json.Canonical(u.Content)
	return err == nil && bytes.Equal(mine, content)
}

// staleDetails is the latest content in the form the command's caller reads.
func staleDetails(cmd pipeline.Command, content json.RawMessage, rev int64) (map[string]any, error) {
	if w, ok := cmd.(sectionWrite); ok {
		return shared.SectionDetails(content, rev, w.sectionRef())
	}
	if w, ok := cmd.(markdownWrite); ok && w.readsMarkdown() {
		md, err := shared.ToMarkdown(content)
		if err != nil {
			return nil, err
		}
		return map[string]any{"contentRevision": rev, "markdown": md}, nil
	}
	return map[string]any{"contentRevision": rev, "content": content}, nil
}

func (revisions) Bump(ctx context.Context, tx pipeline.Tx, item pipeline.ItemRef, content bool) error {
	return port(tx).Bump(ctx, item.Kind, item.ID, content && item.Kind == KindPage, now())
}
