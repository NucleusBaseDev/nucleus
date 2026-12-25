package kb

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// ContentPort is the storage of page content.
type ContentPort interface {
	// PageContent returns the page's tree and content_revision.
	PageContent(ctx context.Context, id string) (json.RawMessage, int64, bool, error)
	SetPageContent(ctx context.Context, id string, content json.RawMessage) error
	// RefPort reads uploaded files and what refers to them, for the
	// write-time file reference check (AD-20).
	files.RefPort
}

func bothContents() error { return shared.Invalid("content", "give content or markdown, not both") }

// ---- kb.UpdatePageContent ---------------------------------------------------

// UpdatePageContent replaces a page's tree, with a tree or with Markdown.
// Markdown keeps the ids of unchanged blocks (AD-8). It is a strict content
// write (AD-10, AD-12): the pipeline's revision check refuses an old
// BaseContentRevision with `stale_revision` carrying the latest
// contentRevision and content (as Markdown for a Markdown write), before the
// handler runs.
type UpdatePageContent struct {
	orgCmd
	PageID              string          `json:"pageId"`
	BaseContentRevision int64           `json:"baseContentRevision"`
	Content             json.RawMessage `json:"content,omitempty"`
	// Markdown is the content as Markdown, instead of Content.
	Markdown *string `json:"markdown,omitempty"`

	json shared.PreparedJSON
}

// Precompute validates a JSON tree before the write transaction,
// so a slow parse holds no write lock.
func (c *UpdatePageContent) Precompute(ctx context.Context) {
	if c.Markdown == nil {
		c.json.Prepare(ctx, c.Content)
	}
}

func (c *UpdatePageContent) readsMarkdown() bool { return c.Markdown != nil }

func (c *UpdatePageContent) Action() string        { return CmdUpdatePageContent }
func (c *UpdatePageContent) Target() access.Target { return c.target(KindPage, c.PageID) }
func (c *UpdatePageContent) ContentBase() (pipeline.ItemRef, int64) {
	return pipeline.ItemRef{Kind: KindPage, ID: c.PageID}, c.BaseContentRevision
}
func (c *UpdatePageContent) ChangesContent(item pipeline.ItemRef) bool { return item.Kind == KindPage }

func updatePageContent(ctx context.Context, tx pipeline.Tx, a access.Actor, c *UpdatePageContent) (any, error) {
	var content json.RawMessage
	var err error
	switch {
	case c.Markdown != nil && !shared.Absent(c.Content):
		return nil, bothContents()
	case c.Markdown == nil && shared.Absent(c.Content):
		return nil, shared.Invalid("content", "content is required")
	case c.Markdown == nil:
		if content, err = c.json.Canonical(c.Content); err != nil {
			return nil, err
		}
	}
	p := port(tx)
	pg, err := livePage(ctx, p, c.PageID)
	if err != nil {
		return nil, err
	}
	stored, _, _, err := p.PageContent(ctx, pg.ID)
	if err != nil {
		return nil, err
	}
	var warnings []string
	if c.Markdown != nil {
		if content, err = fromMarkdown(ctx, p, a, c.OrgID, pg.WorkspaceID, pg.ID, stored, *c.Markdown, &warnings); err != nil {
			return nil, err
		}
	}
	if err := c.store(ctx, p, a, pg.ID, stored, content); err != nil {
		return nil, err
	}
	return contentResult{itemResult{KindPage, pg.ID}, &c.ContentWrites, warnings}, nil
}

// store writes a page's changed tree; the same tree again changes nothing
// and bumps nothing.
func (c *orgCmd) store(ctx context.Context, p ContentPort, a access.Actor, pageID string, stored, content json.RawMessage) error {
	if bytes.Equal(stored, content) {
		return nil
	}
	if err := checkContent(ctx, p, a, c.OrgID, pageID, stored, content); err != nil {
		return err
	}
	if err := p.SetPageContent(ctx, pageID, content); err != nil {
		return err
	}
	c.changed(KindPage, pageID)
	c.Wrote(pipeline.ItemRef{Kind: KindPage, ID: pageID}, content)
	return nil
}

// checkContent refuses a page tree that adds an oversize HTML block
// (shared.CheckHTMLBlocks) or refers to a file the actor may not use
// (files.CheckRefs, AD-20); prev is the page's tree before the write.
func checkContent(ctx context.Context, p files.RefPort, a access.Actor, orgID, pageID string, prev, next json.RawMessage) error {
	if err := shared.CheckHTMLBlocks(ctx, prev, next); err != nil {
		return err
	}
	return files.CheckRefs(ctx, p, a, orgID, files.Item{Kind: files.KindPage, ID: pageID}, prev, next)
}
