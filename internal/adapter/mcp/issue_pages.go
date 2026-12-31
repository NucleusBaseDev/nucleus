package mcp

import (
	"context"
	"encoding/base64"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// An issue's linked pages: listing them, and links made without changing
// either's text.

type linkedPage struct {
	PageID string `json:"pageId"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	// Tag is the effective tag.
	Tag kb.Tag `json:"tag,omitempty"`
	// Content: joined by a reference in the text; Explicit: by an issue link.
	Content  bool `json:"content"`
	Explicit bool `json:"explicit"`
}

func newLinkedPage(p links.LinkedPage, tag kb.Tag) linkedPage {
	return linkedPage{PageID: p.ID, Name: p.Name, Path: p.Path, Tag: tag, Content: p.Content, Explicit: p.Explicit}
}

func linkedPageIDs(pages []links.LinkedPage) []string {
	ids := make([]string, 0, len(pages))
	for _, p := range pages {
		ids = append(ids, p.ID)
	}
	return ids
}

type linkedPages struct {
	// Outgoing pages are those the issue links to; incoming ones link to it.
	Outgoing  []linkedPage `json:"outgoing"`
	Incoming  []linkedPage `json:"incoming"`
	Truncated bool         `json:"truncated,omitempty"`
}

type linkedPagesArgs struct {
	OrgID     string `json:"orgId"`
	Key       string `json:"key"`
	Direction string `json:"direction"`
	Cursor    string `json:"cursor"`
}

type linkedPagesCursor struct {
	Version   int       `json:"v,omitempty"`
	Org       string    `json:"o"`
	Issue     string    `json:"i"`
	Direction string    `json:"d"`
	At        time.Time `json:"t"`
	Page      string    `json:"p"`
	Snapshot  string    `json:"s"`
}

type linkedPagesResult struct {
	Pages      []linkedPage `json:"pages"`
	NextCursor string       `json:"nextCursor,omitempty"`
}

func readLinkedPagesCursor(s string, c *linkedPagesCursor) error {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || strictJSON(b, c) != nil {
		return staleCursor()
	}
	return nil
}

// linkedPagesFrom is where a list of the issue's pages goes on: at its start,
// or where a cursor given for the same list says. Cursors without a version
// are from before links were indexed.
func linkedPagesFrom(in linkedPagesArgs, issueID string) (linkedPagesCursor, error) {
	if in.Cursor == "" {
		return linkedPagesCursor{Version: 2, Org: in.OrgID, Issue: issueID, Direction: in.Direction}, nil
	}
	var cur linkedPagesCursor
	if len(in.Cursor) > 320 {
		return cur, staleCursor()
	}
	if err := readLinkedPagesCursor(in.Cursor, &cur); err != nil {
		return cur, err
	}
	sameList := cur.Org == in.OrgID && cur.Issue == issueID && cur.Direction == in.Direction
	if (cur.Version != 0 && cur.Version != 2) || !sameList || cur.At.IsZero() || !validID(cur.Page) || len(cur.Snapshot) != 22 {
		return cur, staleCursor()
	}
	return cur, nil
}

func (a *adapter) listIssuePages(ctx context.Context, c call, in linkedPagesArgs) (any, error) {
	if in.Direction != "incoming" && in.Direction != "outgoing" {
		return nil, badArguments("direction must be incoming or outgoing")
	}
	// One actor for all three reads: it remembers the grants it looked up.
	actor := c.token.Actor(c.client, c.agent)
	v, ok, err := a.issues.IssueByKey(ctx, actor, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(issues.KindIssue)
	}
	cur, err := linkedPagesFrom(in, v.Issue.ID)
	if err != nil {
		return nil, err
	}
	items, checkpoint, fingerprint, more, ok, err := a.links.IssuePageBatch(ctx, actor, in.OrgID, v.Issue.ID, in.Direction == "incoming", cur.At, cur.Page, 100, cur.Version == 0)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(issues.KindIssue)
	}
	if in.Cursor != "" && cur.Snapshot != fingerprint {
		return nil, staleCursor()
	}
	cur.Snapshot = fingerprint
	tags, err := a.kb.PageTags(ctx, actor, in.OrgID, linkedPageIDs(items))
	if err != nil {
		return nil, err
	}
	out := linkedPagesResult{Pages: []linkedPage{}}
	page := budget{limit: listBudget}
	for _, p := range items {
		e := newLinkedPage(p, tags[p.ID])
		if !page.take(e) {
			out.NextCursor = encodeCursor(cur)
			return out, nil
		}
		out.Pages = append(out.Pages, e)
		cur.At, cur.Page = p.LinkedAt, p.ID
	}
	if more && checkpoint != nil {
		cur.At, cur.Page = checkpoint.LinkedAt, checkpoint.ID
		out.NextCursor = encodeCursor(cur)
	}
	return out, nil
}

type issuePageArgs struct {
	OrgID  string `json:"orgId"`
	Key    string `json:"key"`
	PageID string `json:"pageId"`
}

type issueLink struct {
	Key     string `json:"key"`
	IssueID string `json:"issueId"`
	PageID  string `json:"pageId"`
	// Tag is the page's effective tag.
	Tag kb.Tag `json:"tag,omitempty"`
	// Linked says the issue now has an explicit link to the page.
	Linked  bool   `json:"linked"`
	LinkID  string `json:"linkId,omitempty"`
	Removed *bool  `json:"removed,omitempty"`
}

func (a *adapter) linkIssue(ctx context.Context, c call, in issuePageArgs) (any, error) {
	v, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	var res links.Link
	if err := a.dispatch(ctx, c, links.CmdLinkIssuePage, map[string]any{
		"orgId": in.OrgID, "issueId": v.Issue.ID, "pageId": in.PageID, "linkId": entityID("")}, &res); err != nil {
		return nil, err
	}
	// The link exists: a failure to read the page's tag must not read as a
	// failed link.
	tags, err := a.kb.PageTags(ctx, c.token.Actor(c.client, c.agent), in.OrgID, []string{in.PageID})
	if err != nil {
		a.log.WarnContext(ctx, "mcp: reading a linked page's tag failed", "error", err.Error())
	}
	return issueLink{Key: v.Issue.Key, IssueID: v.Issue.ID, PageID: in.PageID, Tag: tags[in.PageID], Linked: true, LinkID: res.ID}, nil
}

func (a *adapter) unlinkIssue(ctx context.Context, c call, in issuePageArgs) (any, error) {
	v, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	var res links.UnlinkResult
	if err := a.dispatch(ctx, c, links.CmdUnlinkIssuePage, map[string]any{
		"orgId": in.OrgID, "issueId": v.Issue.ID, "pageId": in.PageID}, &res); err != nil {
		return nil, err
	}
	return issueLink{Key: v.Issue.Key, IssueID: v.Issue.ID, PageID: in.PageID, Removed: &res.Removed}, nil
}

func (a *adapter) addIssueListLinkedPagesTool(s *sdk.Server) {
	add(s, "issue_list_linked_pages", "List linked pages", "List linked pages in one direction, newest first. Follow nextCursor until absent. Link or page/workspace visibility changes may invalidate a cursor; restart without it.", reads,
		[]param{orgIDParam, keyParam, required(text("direction", "incoming or outgoing")), text("cursor", "nextCursor from the previous page")}, a.listIssuePages)
}

func (a *adapter) addIssueLinkPageTool(s *sdk.Server) {
	add(s, "issue_link_page", "Link an issue to a page", "Link an issue to a page without changing either's text. Linking "+
		"a linked pair changes nothing.", adds, []param{orgIDParam, keyParam, pageIDParam}, a.linkIssue)
}

func (a *adapter) addIssueUnlinkPageTool(s *sdk.Server) {
	add(s, "issue_unlink_page", "Unlink an issue from a page", "Remove an issue's link to a page. References written in the "+
		"text stay.", changes, []param{orgIDParam, keyParam, pageIDParam}, a.unlinkIssue)
}
