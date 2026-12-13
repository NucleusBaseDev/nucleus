package kb

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Markdown in and out (AD-8) and the page link command (AD-29). The
// conversion itself is internal/doc's.

// markdownWrite is implemented by a content write whose caller reads
// Markdown: its `stale_revision` carries the latest Markdown, not the tree.
type markdownWrite interface{ readsMarkdown() bool }

// sectionWrite is implemented by a section write: its `stale_revision`
// carries only the section it names, at its latest.
type sectionWrite interface{ sectionRef() string }

// sectionDetails are the `stale_revision` details of a section write: the
// latest contentRevision, the section ref resolves to and its Markdown; or
// the whole content's Markdown when ref no longer resolves.
func sectionDetails(content json.RawMessage, rev int64, ref string) (map[string]any, error) {
	d, err := doc.ParseJSON(content)
	if err != nil {
		return nil, err
	}
	s, blocks, err := doc.ResolveSection(d, ref)
	if err != nil {
		return map[string]any{"contentRevision": rev, "markdown": doc.ToMarkdown(d)}, nil
	}
	return map[string]any{"contentRevision": rev, "section": s,
		"markdown": doc.ToMarkdown(&doc.Doc{SchemaVersion: doc.SchemaVersion, Content: blocks})}, nil
}

func bothContents() error { return invalid("content", "give content or markdown, not both") }

// refs resolves the issue keys and page paths of written Markdown, inside the
// write transaction, to items the actor can read. Anything else stays
// unresolved.
type refs struct {
	ctx         context.Context
	p           Port
	actor       access.Actor
	orgID       string
	workspaceID string
	// self is the page whose content is being written: its same-page links
	// resolve against its new tree.
	self string
	err  error // the first storage failure
}

func (r *refs) readable(kind, id string, ok bool, err error) (string, bool) {
	if err != nil {
		if r.err == nil {
			r.err = err
		}
		return "", false
	}
	if !ok || !access.CanRead(r.actor, access.Target{Kind: kind, ID: id, OrgID: r.orgID}) {
		return "", false
	}
	return id, true
}

// KnownFile implements doc.FileResolver: an attachment may name a file of
// this organization the writer may use in this page (files.MayUse, AD-20).
// Any other id is dropped as unknown.
func (r *refs) KnownFile(id string) bool {
	exists, ok, err := files.MayUse(r.ctx, r.p, r.actor, r.orgID, files.Item{Kind: files.KindPage, ID: r.self}, id)
	if err != nil {
		if r.err == nil {
			r.err = err
		}
		return false
	}
	return exists && ok
}

// ResolveIssue implements doc.Resolver.
func (r *refs) ResolveIssue(key string) (string, bool) {
	id, ok, err := r.p.IssueIDByKey(r.ctx, key)
	return r.readable("issue", id, ok, err)
}

// ResolvePage implements doc.Resolver.
func (r *refs) ResolvePage(path string) (string, bool) {
	id, ok, err := r.p.PageIDByPath(r.ctx, r.workspaceID, path)
	return r.readable(KindPage, id, ok, err)
}

// SelfPage implements doc.SelfResolver.
func (r *refs) SelfPage() string { return r.self }

// ResolveSection implements doc.SectionResolver: a heading of a live page
// the actor can read.
func (r *refs) ResolveSection(pageID, ref string) (string, bool) {
	return resolveSection(r.ctx, r.p, r.actor, r.orgID, pageID, ref, &r.err)
}

// resolveSection finds a heading of a live, readable page for a section
// link; storage failures go to *failed.
func resolveSection(ctx context.Context, p Port, a access.Actor, orgID, pageID, ref string, failed *error) (string, bool) {
	if !isUUIDv7(pageID) || !access.CanRead(a, access.Target{Kind: KindPage, ID: pageID, OrgID: orgID}) {
		return "", false
	}
	content, ok, err := p.SectionPageContent(ctx, pageID)
	if err != nil {
		if *failed == nil {
			*failed = err
		}
		return "", false
	}
	if !ok {
		return "", false
	}
	d, err := doc.ParseJSON(content)
	if err != nil {
		return "", false
	}
	s, _, err := doc.ResolveSection(d, ref)
	return s.ID, err == nil
}

// fromMarkdown is the canonical tree of md as the new content of old (nil for
// a new page), keeping the ids of unchanged blocks. self is the page's id.
func fromMarkdown(ctx context.Context, p Port, a access.Actor, orgID, workspaceID, self string, old json.RawMessage, md string, warnings *[]string) (json.RawMessage, error) {
	var prev *doc.Doc
	if old != nil {
		var err error
		if pipeline.PreparingStoredSnapshot(ctx) {
			if err = doc.CheckJSONStructure(old); err != nil {
				return nil, err
			}
			return nil, pipeline.RequirePreparationWithSnapshot(ctx, old, doc.MaxPreparedOldBytes)
		}
		if prev, err = doc.ParsePreparedOld(ctx, old); err != nil {
			return nil, err
		}
	}
	if err := pipeline.RequirePreparation(ctx); err != nil {
		return nil, err
	}
	r := &refs{ctx: ctx, p: p, actor: a, orgID: orgID, workspaceID: workspaceID, self: self}
	d, dropped, err := doc.ConvertPreparedWithWarnings(ctx, prev, md, r)
	*warnings = dropped
	if r.err != nil {
		return nil, r.err
	}
	if err != nil {
		return nil, markdownError(err)
	}
	return encodeContent(d)
}

// markdownError maps a conversion error to its AD-18 code.
func markdownError(err error) error {
	var ve *doc.ValidationError
	switch {
	case errors.Is(err, doc.ErrMarkdownTooLarge):
		return pipeline.Errorf(pipeline.CodeTooLarge, "markdown is over %d bytes", doc.MaxMarkdownBytes)
	case errors.Is(err, doc.ErrMarkdownTooComplex):
		return pipeline.Errorf(pipeline.CodeTooLarge, "markdown exceeds the conversion complexity limit").WithDetails(map[string]any{"reason": "markdown_complexity"})
	case errors.Is(err, doc.ErrIDMatchTooComplex):
		return pipeline.Errorf(pipeline.CodeTooLarge, "block ID matching exceeds the complexity limit").WithDetails(map[string]any{"reason": "block_matching_complexity"})
	case errors.Is(err, doc.ErrNotASection):
		return pipeline.Errorf(pipeline.CodeValidation, "markdown: %s", doc.ErrNotASection.Message).
			WithDetails(map[string]any{"reason": "section_heading"})
	case errors.As(err, &ve):
		return pipeline.Errorf(pipeline.CodeValidation, "markdown: %s", ve.Message).
			WithDetails(map[string]any{"reason": "markdown", "path": ve.Path})
	}
	return sectionError(err)
}

// encodeContent is a valid tree's canonical JSON, within the content limit.
func encodeContent(d *doc.Doc) (json.RawMessage, error) {
	b, err := doc.MarshalJSON(d)
	if err == nil && len(b) > MaxContentBytes {
		return nil, pipeline.Errorf(pipeline.CodeTooLarge, "content is over %d bytes", MaxContentBytes)
	}
	return b, err
}

// toMarkdown is a stored tree's canonical Markdown.
func toMarkdown(content json.RawMessage) (string, error) {
	d, err := doc.ParseJSON(content)
	if err != nil {
		return "", err
	}
	return doc.ToMarkdown(d), nil
}

// sectionError renders a doc.SectionError as `validation` with its
// candidates (AD-31).
func sectionError(err error) error {
	var se *doc.SectionError
	if !errors.As(err, &se) {
		return err
	}
	reason := "section_missing"
	if se.Ambiguous {
		reason = "section_ambiguous"
	}
	return pipeline.Errorf(pipeline.CodeValidation, "%s", se.Error()).
		WithDetails(map[string]any{"reason": reason, "candidates": se.Candidates})
}

// ---- kb.LinkPage ------------------------------------------------------------

// LinkPage appends a paragraph holding one inline reference to the page: to
// another page, to a section of a page, or to an issue (AD-29: a page's links
// are its content). It is a content write like any other (AD-10).
type LinkPage struct {
	orgCmd
	PageID              string `json:"pageId"`
	BaseContentRevision int64  `json:"baseContentRevision"`
	// TargetPageID or IssueKey names the target; Section (a heading's block
	// id, text or path) narrows a target page to that section.
	TargetPageID string `json:"targetPageId,omitempty"`
	Section      string `json:"section,omitempty"`
	IssueKey     string `json:"issueKey,omitempty"`
	// Text is the link's text; by default the target's key, name or heading.
	Text string `json:"text,omitempty"`
}

func (c *LinkPage) Action() string        { return CmdLinkPage }
func (c *LinkPage) Target() access.Target { return c.target(KindPage, c.PageID) }
func (c *LinkPage) ContentBase() (pipeline.ItemRef, int64) {
	return pipeline.ItemRef{Kind: KindPage, ID: c.PageID}, c.BaseContentRevision
}
func (c *LinkPage) ChangesContent(item pipeline.ItemRef) bool { return item.Kind == KindPage }
func (c *LinkPage) readsMarkdown() bool                       { return true }

// PageLinked is kb.LinkPage's result: BlockID is the appended paragraph.
type PageLinked struct {
	PageWritten
	BlockID string `json:"blockId"`
}

type linkResult struct {
	contentResult
	blockID string
}

func (r linkResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	pg, err := pageWritten(ctx, port(tx), r.id, r.w)
	if err != nil {
		return nil, err
	}
	return PageLinked{PageWritten: pg, BlockID: r.blockID}, nil
}

func linkPage(ctx context.Context, tx pipeline.Tx, a access.Actor, c *LinkPage) (any, error) {
	switch {
	case (c.TargetPageID == "") == (c.IssueKey == ""):
		return nil, invalid("target", "give one target: a page or an issue key")
	case c.Section != "" && c.TargetPageID == "":
		return nil, invalid("target", "a section needs its target page")
	}
	text := strings.Join(strings.Fields(c.Text), " ")
	if utf8.RuneCountInString(text) > MaxLinkTextLen {
		return nil, invalid("text_long", "the link text is over %d characters", MaxLinkTextLen)
	}
	p := port(tx)
	pg, err := livePage(ctx, p, c.PageID)
	if err != nil {
		return nil, err
	}
	node, err := c.reference(ctx, p, a, text)
	if err != nil {
		return nil, err
	}
	stored, _, _, err := p.PageContent(ctx, pg.ID)
	if err != nil {
		return nil, err
	}
	d, err := doc.ParseJSON(stored)
	if err != nil {
		return nil, err
	}
	blockID := doc.NewID()
	d.Content = append(d.Content, &doc.Node{
		Type: doc.TypeParagraph, Attrs: map[string]any{"id": blockID}, Content: []*doc.Node{node},
	})
	if err := doc.Validate(d); err != nil {
		return nil, err
	}
	content, err := encodeContent(d)
	if err != nil {
		return nil, err
	}
	if err := checkFileRefs(ctx, p, a, c.OrgID, pg.ID, stored, content); err != nil {
		return nil, err
	}
	if err := p.SetPageContent(ctx, pg.ID, content); err != nil {
		return nil, err
	}
	c.changed(KindPage, pg.ID)
	c.Wrote(pipeline.ItemRef{Kind: KindPage, ID: pg.ID}, content)
	return linkResult{contentResult{itemResult{KindPage, pg.ID}, &c.ContentWrites, nil}, blockID}, nil
}

// reference is the inline node for the command's target, which must be live
// and readable.
func (c *LinkPage) reference(ctx context.Context, p Port, a access.Actor, text string) (*doc.Node, error) {
	label := func(fallback string) string {
		if text != "" {
			return text
		}
		return fallback
	}
	if c.IssueKey != "" {
		key := strings.ToUpper(strings.TrimSpace(c.IssueKey))
		r := &refs{ctx: ctx, p: p, actor: a, orgID: c.OrgID}
		id, ok := r.ResolveIssue(key)
		if r.err != nil {
			return nil, r.err
		}
		if !ok {
			return nil, notFound("issue")
		}
		return &doc.Node{Type: doc.TypeIssueRef, Attrs: map[string]any{"issueId": id, "text": label(key)}}, nil
	}
	if err := checkID("targetPageId", c.TargetPageID); err != nil {
		return nil, err
	}
	target, err := livePage(ctx, p, c.TargetPageID)
	if err != nil {
		return nil, err
	}
	if !access.CanRead(a, c.target(KindPage, target.ID)) {
		return nil, notFound(KindPage)
	}
	if c.Section == "" {
		return &doc.Node{Type: doc.TypePageLink, Attrs: map[string]any{"pageId": target.ID, "text": label(target.Name)}}, nil
	}
	content, _, _, err := p.PageContent(ctx, target.ID)
	if err != nil {
		return nil, err
	}
	d, err := doc.ParseJSON(content)
	if err != nil {
		return nil, err
	}
	s, _, err := doc.ResolveSection(d, c.Section)
	if err != nil {
		return nil, sectionError(err)
	}
	name := s.Text
	if name == "" {
		name = target.Name
	}
	return &doc.Node{Type: doc.TypeSectionLink, Attrs: map[string]any{"pageId": target.ID, "blockId": s.ID, "text": label(name)}}, nil
}
