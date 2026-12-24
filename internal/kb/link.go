package kb

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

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
		return nil, shared.Invalid("target", "give one target: a page or an issue key")
	case c.Section != "" && c.TargetPageID == "":
		return nil, shared.Invalid("target", "a section needs its target page")
	}
	text := strings.Join(strings.Fields(c.Text), " ")
	if utf8.RuneCountInString(text) > MaxLinkTextLen {
		return nil, shared.Invalid("text_long", "the link text is over %d characters", MaxLinkTextLen)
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
	content, err := shared.EncodeContent(d, shared.MaxContentBytes)
	if err != nil {
		return nil, err
	}
	if err := c.store(ctx, p, a, pg.ID, stored, content); err != nil {
		return nil, err
	}
	return linkResult{contentResult{itemResult{KindPage, pg.ID}, &c.ContentWrites, nil}, blockID}, nil
}

// linkPort reads what a link names.
type linkPort interface {
	PageLookup
	ContentPort
	MarkdownPort
}

// reference is the inline node for the command's target, which must be live
// and readable.
func (c *LinkPage) reference(ctx context.Context, p linkPort, a access.Actor, text string) (*doc.Node, error) {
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
			return nil, shared.NotFound("issue")
		}
		return &doc.Node{Type: doc.TypeIssueRef, Attrs: map[string]any{"issueId": id, "text": label(key)}}, nil
	}
	if err := shared.CheckID("targetPageId", c.TargetPageID); err != nil {
		return nil, err
	}
	target, err := livePage(ctx, p, c.TargetPageID)
	if err != nil {
		return nil, err
	}
	if !access.CanRead(a, c.target(KindPage, target.ID)) {
		return nil, shared.NotFound(KindPage)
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
