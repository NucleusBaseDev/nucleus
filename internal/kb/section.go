package kb

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// ---- kb.UpdatePageSection ---------------------------------------------------

// UpdatePageSection replaces one section of a page (AD-31) with Markdown: the
// section's heading and everything under it. Empty Markdown deletes the
// section; otherwise it must start with a heading. Blocks outside the section
// keep their ids and bytes; those inside keep their ids by the AD-8 matching.
// When Section names no heading and After is given, the Markdown is inserted
// as a new section after the section After names, or at the end for "end";
// After with a Section that exists is refused (section_exists).
// It is a strict content write on the whole page (AD-10, AD-12): a stale base
// is refused with the latest contentRevision and the section's Markdown.
type UpdatePageSection struct {
	orgCmd
	PageID              string `json:"pageId"`
	BaseContentRevision int64  `json:"baseContentRevision"`
	Section             string `json:"section"`
	After               string `json:"after,omitempty"`
	Markdown            string `json:"markdown"`
}

func (c *UpdatePageSection) Action() string        { return CmdUpdatePageSection }
func (c *UpdatePageSection) Target() access.Target { return c.target(KindPage, c.PageID) }
func (c *UpdatePageSection) ContentBase() (pipeline.ItemRef, int64) {
	return pipeline.ItemRef{Kind: KindPage, ID: c.PageID}, c.BaseContentRevision
}
func (c *UpdatePageSection) ChangesContent(item pipeline.ItemRef) bool { return item.Kind == KindPage }
func (c *UpdatePageSection) readsMarkdown() bool                       { return true }
func (c *UpdatePageSection) sectionRef() string                        { return c.Section }

func updatePageSection(ctx context.Context, tx pipeline.Tx, a access.Actor, c *UpdatePageSection) (any, error) {
	if strings.TrimSpace(c.Section) == "" {
		return nil, shared.Invalid("section", "section is required")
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
	content, warnings, err := c.edit(ctx, p, a, pg, stored)
	if err != nil {
		return nil, err
	}
	if err := c.store(ctx, p, a, pg.ID, stored, content); err != nil {
		return nil, err
	}
	return contentResult{itemResult{KindPage, pg.ID}, &c.ContentWrites, warnings}, nil
}

// edit is the page's stored tree with the section replaced, or added.
func (c *UpdatePageSection) edit(ctx context.Context, p MarkdownPort, a access.Actor, pg PageMeta, stored json.RawMessage) (content json.RawMessage, warnings []string, err error) {
	if err := pipeline.RequirePreparation(ctx); err != nil {
		return nil, nil, err
	}
	d, err := doc.ParseJSON(stored)
	if err != nil {
		return nil, nil, err
	}
	if c.After != "" {
		if _, _, err := doc.ResolveSection(d, c.Section); err == nil {
			return nil, nil, shared.Invalid("section_exists", "the section already exists: give after only for a new section")
		}
	}
	r := &refs{ctx: ctx, p: p, actor: a, orgID: c.OrgID, workspaceID: pg.WorkspaceID, self: pg.ID}
	next, warnings, err := doc.ReplaceSection(ctx, d, c.Section, c.Markdown, r)
	var se *doc.SectionError
	if errors.As(err, &se) && !se.Ambiguous && c.After != "" && strings.TrimSpace(c.Markdown) != "" {
		// A missing section is added where After says.
		next, warnings, err = doc.InsertSection(ctx, d, doc.Position{After: c.After}, c.Markdown, r)
	}
	if r.err != nil {
		return nil, nil, r.err
	}
	if err != nil {
		return nil, nil, markdownError(err)
	}
	content, err = shared.EncodeContent(next, shared.MaxContentBytes)
	return content, warnings, err
}
