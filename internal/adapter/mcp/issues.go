package mcp

import (
	"context"
	"encoding/base64"
	"slices"
	"strconv"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// The issue and link tools (FR-59): each wraps issues' and links' commands
// and queries. Descriptions are converted by issues, never here.

type issueEntry struct {
	Key       string `json:"key"`
	IssueID   string `json:"issueId"`
	ProjectID string `json:"projectId"`
	Title     string `json:"title"`
	Status    string `json:"status,omitempty"`
	StatusID  string `json:"statusId"`
	Type      string `json:"type,omitempty"`
	TypeID    string `json:"typeId"`
	Priority  string `json:"priority"`
	// Assignee is the assignee's username, "" when unassigned.
	Assignee string `json:"assignee"`
	// Labels are the names of the issue's labels.
	Labels []string `json:"labels"`
	// DueDate is a calendar date, YYYY-MM-DD, "" when none.
	DueDate string `json:"dueDate"`
	// Custom holds the custom attribute values by name; a user attribute's
	// value is the username.
	Custom          map[string]any `json:"custom"`
	Revision        int64          `json:"revision"`
	ContentRevision int64          `json:"contentRevision"`
	CreatedAt       time.Time      `json:"createdAt"`
	UpdatedAt       time.Time      `json:"updatedAt"`
	Warnings        []string       `json:"warnings,omitempty"`
}

// newIssueEntry renders an issue, naming its status, type and labels from
// the project's lists.
func newIssueEntry(i issues.Issue, statuses []issues.Status, types []issues.IssueType, labels []issues.Label) issueEntry {
	e := issueEntry{Key: i.Key, IssueID: i.ID, ProjectID: i.ProjectID, Title: i.Title, StatusID: i.StatusID, TypeID: i.TypeID,
		Priority: i.Priority, Assignee: i.AssigneeName, Labels: []string{}, DueDate: i.DueDate, Custom: i.Custom,
		Revision: i.Revision, ContentRevision: i.ContentRevision, CreatedAt: i.CreatedAt, UpdatedAt: i.UpdatedAt}
	if e.Custom == nil {
		e.Custom = map[string]any{}
	}
	for _, id := range i.LabelIDs {
		if k := slices.IndexFunc(labels, func(l issues.Label) bool { return l.ID == id }); k >= 0 {
			e.Labels = append(e.Labels, labels[k].Name)
		}
	}
	if k := slices.IndexFunc(statuses, func(s issues.Status) bool { return s.ID == i.StatusID }); k >= 0 {
		e.Status = statuses[k].Name
	}
	if k := slices.IndexFunc(types, func(t issues.IssueType) bool { return t.ID == i.TypeID }); k >= 0 {
		e.Type = types[k].Name
	}
	return e
}

type projectEntry struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	KeyPrefix string `json:"keyPrefix"`
}

type statusEntry struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
}

type typeEntry struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type labelEntry struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type issueListing struct {
	Project  projectEntry  `json:"project"`
	Statuses []statusEntry `json:"statuses"`
	Types    []typeEntry   `json:"types"`
	Labels   []labelEntry  `json:"labels"`
	// Members are the usernames an issue of the project may be assigned to.
	Members []string `json:"members"`
	// Attributes are the custom attributes that apply to the project.
	Attributes []attributeEntry `json:"attributes"`
	Issues     []issueEntry     `json:"issues"`
	// Groups count the whole filtered list per value of the group asked.
	Groups     []groupEntry `json:"groups,omitempty"`
	NextCursor string       `json:"nextCursor,omitempty"`
}

// groupEntry is one group of issue_list: the value by name ("" for no
// assignee or no label) and the issues with it.
type groupEntry struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

// issueCursor is where the next page of a project's issues starts: after
// the issue number Before in the order Sort ("" for newest first), as the
// list's own cursor After says (with that issue's sort key).
type issueCursor struct {
	Project string `json:"p"`
	Before  int64  `json:"b"`
	Sort    string `json:"s,omitempty"`
	After   string `json:"a,omitempty"`
}

// issueBatch is how many issues one page of issue_list reads at most.
const issueBatch = 100

type issueListArgs struct {
	OrgID     string   `json:"orgId"`
	ProjectID string   `json:"projectId"`
	Cursor    string   `json:"cursor"`
	Status    []string `json:"status"`
	Type      []string `json:"type"`
	Assignee  []string `json:"assignee"`
	Priority  []string `json:"priority"`
	Label     []string `json:"label"`
	Due       []string `json:"due"`
	Text      string   `json:"text"`
	Sort      string   `json:"sort"`
	Dir       string   `json:"dir"`
	Group     string   `json:"group"`
	Today     string   `json:"today"`
}

func (a *adapter) listIssues(ctx context.Context, c call, in issueListArgs) (any, error) {
	q := issues.ListQuery{Statuses: in.Status, Types: in.Type, Assignees: in.Assignee, Priorities: in.Priority,
		Labels: in.Label, Due: in.Due, Text: in.Text, Sort: in.Sort, Dir: in.Dir, Group: in.Group, Today: in.Today}
	order := issues.ListOrder(q)
	before := ""
	if in.Cursor != "" {
		var cur issueCursor
		if err := readCursor(in.Cursor, &cur); err != nil {
			return nil, err
		}
		if cur.Project != in.ProjectID || cur.Before <= 0 || cur.Sort != order {
			return nil, staleCursor()
		}
		before = cur.After
		if before == "" {
			// Cursors of newest first from before sorting existed.
			before = strconv.FormatInt(cur.Before, 10)
		}
		// Groups come with the first page only.
		q.Group = ""
	}
	l, ok, err := a.issues.Issues(ctx, c.token.Actor(c.client), in.OrgID, in.ProjectID, q, before, issueBatch)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(issues.KindProject)
	}
	out := issueListing{
		Project:  projectEntry{ID: l.Project.ID, Name: l.Project.Name, KeyPrefix: l.Project.KeyPrefix},
		Statuses: []statusEntry{}, Types: []typeEntry{}, Labels: []labelEntry{}, Members: []string{}, Issues: []issueEntry{},
		Attributes: attributeEntries(l.Attributes),
	}
	names := map[string]string{}
	for _, lb := range l.Labels {
		out.Labels = append(out.Labels, labelEntry{ID: lb.ID, Name: lb.Name, Color: lb.Color})
		names[lb.ID] = lb.Name
	}
	for _, m := range l.Members {
		out.Members = append(out.Members, m.Username)
		names[m.UserID] = m.Username
	}
	for _, s := range l.Statuses {
		out.Statuses = append(out.Statuses, statusEntry{ID: s.ID, Name: s.Name, Category: s.Category})
		names[s.ID] = s.Name
	}
	for _, t := range l.Types {
		out.Types = append(out.Types, typeEntry{ID: t.ID, Name: t.Name})
		names[t.ID] = t.Name
	}
	for _, g := range l.Groups {
		v := g.Value
		if n, ok := names[v]; ok {
			v = n
		}
		out.Groups = append(out.Groups, groupEntry{Value: v, Count: g.Count})
	}
	page := budget{limit: listBudget}
	var last int64
	after := ""
	for k, i := range l.Issues {
		e := newIssueEntry(i, l.Statuses, l.Types, l.Labels)
		nameCustom(&e, i, l.Attributes, l.Members)
		if !page.take(e) {
			out.NextCursor = encodeCursor(issueCursor{Project: in.ProjectID, Before: last, Sort: order, After: after})
			return out, nil
		}
		out.Issues = append(out.Issues, e)
		last, after = i.Number, l.CursorAfter(k)
	}
	if l.NextCursor != "" {
		out.NextCursor = encodeCursor(issueCursor{Project: in.ProjectID, Before: last, Sort: order, After: after})
	}
	return out, nil
}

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

type linkedPages struct {
	// Outgoing pages are those the issue links to; incoming ones link to it.
	Outgoing  []linkedPage `json:"outgoing"`
	Incoming  []linkedPage `json:"incoming"`
	Truncated bool         `json:"truncated,omitempty"`
}

// issueRef is another issue as issue_get names it: its parent, a
// sub-issue, or the other end of a typed link.
type issueRef struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

// typedLink is a typed link as the issue read sees it: "BLD-2 blocks
// BLD-5" reads type "blocks" on BLD-2 and "is blocked by" on BLD-5.
type typedLink struct {
	LinkID string   `json:"linkId"`
	Type   string   `json:"type"`
	Issue  issueRef `json:"issue"`
}

type issueRead struct {
	issueEntry
	Description string `json:"description"`
	// Attributes are the custom attributes that apply to the issue.
	Attributes []attributeEntry `json:"attributes"`
	// Parent is the parent issue, absent for a top-level issue.
	Parent    *issueRef   `json:"parent,omitempty"`
	SubIssues []issueRef  `json:"subIssues"`
	Links     []typedLink `json:"links"`
	// LinksTruncated says links stopped at the server's cap (1,000).
	LinksTruncated bool        `json:"linksTruncated,omitempty"`
	LinkedPages    linkedPages `json:"linkedPages"`
}

type keyArgs struct {
	OrgID string `json:"orgId"`
	Key   string `json:"key"`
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

func (a *adapter) listIssuePages(ctx context.Context, c call, in linkedPagesArgs) (any, error) {
	if in.Direction != "incoming" && in.Direction != "outgoing" {
		return nil, badArguments("direction must be incoming or outgoing")
	}
	actor := c.token.Actor(c.client)
	v, ok, err := a.issues.IssueByKey(ctx, actor, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(issues.KindIssue)
	}
	cur := linkedPagesCursor{Version: 2, Org: in.OrgID, Issue: v.Issue.ID, Direction: in.Direction}
	if in.Cursor != "" {
		cur = linkedPagesCursor{}
		if len(in.Cursor) > 320 {
			return nil, staleCursor()
		}
		if err := readLinkedPagesCursor(in.Cursor, &cur); err != nil {
			return nil, err
		}
		if (cur.Version != 0 && cur.Version != 2) || cur.Org != in.OrgID || cur.Issue != v.Issue.ID || cur.Direction != in.Direction || cur.At.IsZero() || !validID(cur.Page) || len(cur.Snapshot) != 22 {
			return nil, staleCursor()
		}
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
	ids := make([]string, 0, len(items))
	for _, p := range items {
		ids = append(ids, p.ID)
	}
	tags, err := a.kb.PageTags(ctx, actor, in.OrgID, ids)
	if err != nil {
		return nil, err
	}
	out := linkedPagesResult{Pages: []linkedPage{}}
	page := budget{limit: listBudget}
	for _, p := range items {
		e := linkedPage{PageID: p.ID, Name: p.Name, Path: p.Path, Tag: tags[p.ID], Content: p.Content, Explicit: p.Explicit}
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

func (a *adapter) getIssue(ctx context.Context, c call, in keyArgs) (any, error) {
	actor := c.token.Actor(c.client)
	v, ok, err := a.issues.IssueMarkdown(ctx, actor, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(issues.KindIssue)
	}
	l, ok, err := a.links.IssueLinks(ctx, actor, in.OrgID, v.Issue.ID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(issues.KindIssue)
	}
	var ids []string
	for _, p := range slices.Concat(l.Outgoing, l.Incoming) {
		ids = append(ids, p.ID)
	}
	tags, err := a.kb.PageTags(ctx, actor, in.OrgID, ids)
	if err != nil {
		return nil, err
	}
	statusName := func(id string) string {
		if k := slices.IndexFunc(v.Statuses, func(s issues.Status) bool { return s.ID == id }); k >= 0 {
			return v.Statuses[k].Name
		}
		return ""
	}
	out := issueRead{
		issueEntry:  newIssueEntry(v.Issue.Issue, v.Statuses, v.Types, v.Labels),
		Description: v.Markdown,
		Attributes:  attributeEntries(v.Attributes),
		SubIssues:   []issueRef{},
		Links:       []typedLink{},
		LinkedPages: linkedPages{Truncated: l.Truncated},
	}
	nameCustom(&out.issueEntry, v.Issue.Issue, v.Attributes, v.Members)
	out.LinksTruncated = l.TypedTruncated
	if p := v.Parent; p != nil {
		out.Parent = &issueRef{Key: p.Key, Title: p.Title, Status: statusName(p.StatusID)}
	}
	for _, s := range v.SubIssues {
		out.SubIssues = append(out.SubIssues, issueRef{Key: s.Key, Title: s.Title, Status: statusName(s.StatusID)})
	}
	for _, t := range l.Typed {
		out.Links = append(out.Links, typedLink{LinkID: t.LinkID, Type: t.Type,
			Issue: issueRef{Key: t.Issue.Key, Title: t.Issue.Title, Status: t.Issue.Status.Name}})
	}
	page := budget{limit: listBudget}
	take := func(from []links.LinkedPage) []linkedPage {
		to := []linkedPage{}
		for _, p := range from {
			e := linkedPage{PageID: p.ID, Name: p.Name, Path: p.Path, Tag: tags[p.ID], Content: p.Content, Explicit: p.Explicit}
			if !page.take(e) {
				out.LinkedPages.Truncated = true
				break
			}
			to = append(to, e)
		}
		return to
	}
	out.LinkedPages.Outgoing = take(l.Outgoing)
	out.LinkedPages.Incoming = take(l.Incoming)
	return out, nil
}

type issueSectionRead struct {
	Key             string     `json:"key"`
	IssueID         string     `json:"issueId"`
	ContentRevision int64      `json:"contentRevision"`
	Section         kb.Section `json:"section"`
	Markdown        string     `json:"markdown"`
}

func (a *adapter) readIssueSection(ctx context.Context, c call, in struct {
	OrgID   string `json:"orgId"`
	Key     string `json:"key"`
	Section string `json:"section"`
}) (any, error) {
	s, ok, err := a.issues.DescriptionSection(ctx, c.token.Actor(c.client), in.OrgID, in.Key, in.Section)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(issues.KindIssue)
	}
	return issueSectionRead{Key: s.Key, IssueID: s.IssueID, ContentRevision: s.ContentRevision, Section: s.Section,
		Markdown: s.Markdown}, nil
}

// issueByKey reads the issue a write names.
func (a *adapter) issueByKey(ctx context.Context, c call, orgID, key string) (issues.IssueView, error) {
	v, ok, err := a.issues.IssueByKey(ctx, c.token.Actor(c.client), orgID, key)
	if err == nil && !ok {
		err = shared.NotFound(issues.KindIssue)
	}
	return v, err
}

// issueCommand dispatches a command on the issue with the key and renders the
// issue's new row.
func (a *adapter) issueCommand(ctx context.Context, c call, name string, in keyArgs, payload map[string]any) (any, error) {
	v, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	payload["orgId"], payload["issueId"] = in.OrgID, v.Issue.ID
	var res issues.IssueWritten
	if err := a.dispatch(ctx, c, name, payload, &res); err != nil {
		return nil, err
	}
	// A write's result names no assignee: the issue's members (or, for one
	// who left, the earlier read) do.
	switch k := slices.IndexFunc(v.Members, func(m issues.Member) bool { return m.UserID == res.AssigneeID }); {
	case k >= 0:
		res.AssigneeName = v.Members[k].Username
	case res.AssigneeID == v.Issue.AssigneeID:
		res.AssigneeName = v.Issue.AssigneeName
	}
	out := newIssueEntry(res.Issue, v.Statuses, v.Types, v.Labels)
	nameCustom(&out, res.Issue, v.Attributes, v.Members)
	out.Warnings = res.Warnings
	return out, nil
}

type createIssueArgs struct {
	OrgID       string  `json:"orgId"`
	ProjectID   string  `json:"projectId"`
	Title       string  `json:"title"`
	Status      string  `json:"status"`
	Type        string  `json:"type"`
	Priority    string  `json:"priority"`
	Description *string `json:"description"`
	IssueID     string  `json:"issueId"`
	Parent      string  `json:"parent"`
}

func (a *adapter) createIssue(ctx context.Context, c call, in createIssueArgs) (any, error) {
	payload := map[string]any{"orgId": in.OrgID, "projectId": in.ProjectID, "issueId": entityID(in.IssueID),
		"title": in.Title, "status": in.Status, "type": in.Type, "priority": in.Priority, "parent": in.Parent}
	if in.Description != nil {
		payload["markdown"] = *in.Description
	}
	var res issues.IssueWritten
	if err := a.dispatch(ctx, c, issues.CmdCreateIssue, payload, &res); err != nil {
		return nil, err
	}
	// The issue exists: a failure to name its status and type must not read
	// as a failed create.
	v, _, err := a.issues.IssueByKey(ctx, c.token.Actor(c.client), in.OrgID, res.Key)
	if err != nil {
		a.log.WarnContext(ctx, "mcp: reading a created issue failed", "error", err.Error())
	}
	out := newIssueEntry(res.Issue, v.Statuses, v.Types, v.Labels)
	out.Warnings = res.Warnings
	return out, nil
}

type createManyArgs struct {
	OrgID     string `json:"orgId"`
	ProjectID string `json:"projectId"`
	BatchID   string `json:"batchId"`
	Issues    []struct {
		ClientID    string  `json:"clientId"`
		Title       string  `json:"title"`
		Status      string  `json:"status"`
		Type        string  `json:"type"`
		Priority    string  `json:"priority"`
		Description *string `json:"description"`
		Parent      string  `json:"parent"`
	} `json:"issues"`
}

type createdIssue struct {
	Index    int      `json:"index"`
	ClientID string   `json:"clientId,omitempty"`
	Key      string   `json:"key"`
	IssueID  string   `json:"issueId"`
	Title    string   `json:"title"`
	Warnings []string `json:"warnings,omitempty"`
}

type createdIssues struct {
	Issues []createdIssue `json:"issues"`
}

func (a *adapter) createIssues(ctx context.Context, c call, in createManyArgs) (any, error) {
	items := make([]issues.NewIssue, len(in.Issues))
	for k, i := range in.Issues {
		items[k] = issues.NewIssue{ClientID: i.ClientID, Title: i.Title, Status: i.Status, Type: i.Type, Priority: i.Priority, Markdown: i.Description, Parent: i.Parent}
	}
	var res issues.IssuesCreated
	// The batch id is the command id, so a repeated batch creates nothing.
	if err := a.dispatchAs(ctx, c, entityID(in.BatchID), issues.CmdCreateIssues, map[string]any{
		"orgId": in.OrgID, "projectId": in.ProjectID, "issues": items}, &res); err != nil {
		return nil, err
	}
	out := createdIssues{Issues: []createdIssue{}}
	for _, i := range res.Issues {
		out.Issues = append(out.Issues, createdIssue{Index: i.Index, ClientID: i.ClientID, Key: i.Key, IssueID: i.ID, Title: i.Title, Warnings: i.Warnings})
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
	tags, err := a.kb.PageTags(ctx, c.token.Actor(c.client), in.OrgID, []string{in.PageID})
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

type issuesLinkArgs struct {
	OrgID  string `json:"orgId"`
	Key    string `json:"key"`
	Type   string `json:"type"`
	To     string `json:"to"`
	LinkID string `json:"linkId"`
}

type issuesLink struct {
	LinkID  string `json:"linkId"`
	Key     string `json:"key"`
	Type    string `json:"type"`
	To      string `json:"to"`
	Removed *bool  `json:"removed,omitempty"`
}

func (a *adapter) linkIssues(ctx context.Context, c call, in issuesLinkArgs) (any, error) {
	from, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	to, err := a.issueByKey(ctx, c, in.OrgID, in.To)
	if err != nil {
		return nil, err
	}
	var res links.Link
	if err := a.dispatch(ctx, c, links.CmdLinkIssues, map[string]any{"orgId": in.OrgID, "linkId": entityID(""),
		"fromIssueId": from.Issue.ID, "toIssueId": to.Issue.ID, "type": in.Type}, &res); err != nil {
		return nil, err
	}
	return issuesLink{LinkID: res.ID, Key: from.Issue.Key, Type: res.LinkType, To: to.Issue.Key}, nil
}

func (a *adapter) unlinkIssues(ctx context.Context, c call, in issuesLinkArgs) (any, error) {
	if (in.LinkID == "") == (in.To == "" && in.Type == "") {
		return nil, badArguments("give linkId, or type and to")
	}
	from, err := a.issueByKey(ctx, c, in.OrgID, in.Key)
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"orgId": in.OrgID, "issueId": from.Issue.ID}
	out := issuesLink{LinkID: in.LinkID, Key: from.Issue.Key, Type: in.Type, To: in.To}
	if in.LinkID != "" {
		payload["linkId"] = in.LinkID
		// Name the link being removed: how it reads from this issue, and the other issue.
		l, ok, err := a.links.IssueLinks(ctx, c.token.Actor(c.client), in.OrgID, from.Issue.ID)
		if err != nil {
			return nil, err
		}
		for _, t := range l.Typed {
			if ok && t.LinkID == in.LinkID {
				out.Type, out.To = t.Type, t.Issue.Key
			}
		}
	} else {
		if in.To == "" || in.Type == "" {
			return nil, badArguments("give both type and to")
		}
		to, err := a.issueByKey(ctx, c, in.OrgID, in.To)
		if err != nil {
			return nil, err
		}
		payload["otherIssueId"], payload["type"] = to.Issue.ID, in.Type
		out.To = to.Issue.Key
	}
	var res links.UnlinkResult
	if err := a.dispatch(ctx, c, links.CmdUnlinkIssues, payload, &res); err != nil {
		return nil, err
	}
	out.Removed = &res.Removed
	return out, nil
}

// addOrderTools adds the project's order by hand (issues.Reorder).
func (a *adapter) addOrderTools(s *sdk.Server) {
	orgID := required(text("orgId", "organization id, from org_list"))
	key := required(text("key", "issue key, such as BLD-3"))
	add(s, "issue_reorder", "Move an issue in its project's order", "Place an issue in its project's order by hand, the one "+
		"issue_list gives with sort manual and everyone in the project shares: directly after one issue, directly before "+
		"another, or between the two. New issues go on top. The last write wins.", changes,
		[]param{orgID, key, text("after", "key of the issue to place it directly after"),
			text("before", "key of the issue to place it directly before")},
		func(ctx context.Context, c call, in struct {
			OrgID  string `json:"orgId"`
			Key    string `json:"key"`
			After  string `json:"after"`
			Before string `json:"before"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdReorder, keyArgs{in.OrgID, in.Key}, map[string]any{"after": in.After, "before": in.Before})
		})
}

func (a *adapter) addIssueTools(s *sdk.Server) {
	orgID := required(text("orgId", "organization id, from org_list"))
	projectID := required(text("projectId", "project id, from org_list"))
	key := required(text("key", "issue key, such as BLD-3"))
	title := required(text("title", "issue title, at most "+strconv.Itoa(issues.MaxTitleLen)+" characters"))
	status := text("status", "status name or id, from issue_list; by default the first unstarted status")
	kind := text("type", "type name or id, from issue_list; by default the first type")
	priority := enum("priority", "none, low, medium, high or urgent; by default none", issues.Priorities)
	description := text("description", "Markdown")
	parent := text("parent", "key of an issue of the same project to make this a sub-issue of, such as BLD-3")

	filter := func(name, what string) param {
		return param{name: name, schema: map[string]any{"type": "array", "items": map[string]any{"type": "string"},
			"description": what + "; an issue matches any of them"}}
	}
	add(s, "issue_today", "List today's issues", "List your open assigned issues due today or overdue in accessible projects. Omit workspaceId for all workspaces. Follow nextCursor with the same scope.", reads,
		[]param{orgID, text("workspaceId", "optional workspace id"), text("cursor", "nextCursor from the previous page")},
		func(ctx context.Context, c call, in struct {
			OrgID       string `json:"orgId"`
			WorkspaceID string `json:"workspaceId"`
			Cursor      string `json:"cursor"`
		}) (any, error) {
			actor := c.token.Actor(c.client)
			_, ok, err := a.org.Org(ctx, actor, in.OrgID)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, shared.NotFound("organization")
			}
			l, ok, err := a.issues.Today(ctx, actor, in.OrgID, in.WorkspaceID, in.Cursor, issueBatch)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, shared.NotFound("scope")
			}
			page := budget{limit: listBudget}
			for k, item := range l.Items {
				if !page.take(item) {
					l.NextCursor = l.CursorAfter(k - 1)
					l.Items = l.Items[:k]
					break
				}
			}
			return l, nil
		})
	add(s, "issue_list", "List issues", "List one project's issues, newest first unless sorted, with the project's statuses, "+
		"types, labels and members (the usernames its issues may be assigned to). Filters combine: an issue must pass "+
		"every filter given. With group, groups counts the whole filtered list per value. An unknown value is refused "+
		"with the valid ones. Paginated by nextCursor (keep the same filters and sort).", reads,
		[]param{orgID, projectID, text("cursor", "nextCursor of the previous page; omit for the first page"),
			filter("status", "status names or ids"), filter("type", "type names or ids"),
			filter("assignee", "usernames, or none for unassigned"), filter("priority", "priorities: none, low, medium, high, urgent"),
			filter("label", "label names or ids, or none for issues without a label"),
			filter("due", "due dates: overdue, today, week (the next 7 days), none or any"),
			text("text", "text the title contains, case ignored"),
			enum("sort", "number (default), title, status, type, priority, assignee, due, created, updated or manual (the order people give the issues by hand, first to last)", issues.SortFields),
			enum("dir", "asc or desc; by default newest first for number, created and updated, urgent first for priority, else ascending", []string{"asc", "desc"}),
			enum("group", "count the filtered issues per status, type, assignee, priority or label", issues.GroupFields),
			text("today", "your local date, YYYY-MM-DD, for the due filters; by default today in UTC")},
		a.listIssues)
	add(s, "issue_get", "Read an issue", "Read an issue by its key: its description as Markdown, revision, contentRevision, "+
		"its parent and sub-issues (with their status), its typed links to other issues and its linked pages. If "+
		"linkedPages is truncated, use issue_list_linked_pages for complete traversal.", reads, []param{orgID, key}, a.getIssue)
	add(s, "issue_list_linked_pages", "List linked pages", "List linked pages in one direction, newest first. Follow nextCursor until absent. Link or page/workspace visibility changes may invalidate a cursor; restart without it.", reads,
		[]param{orgID, key, required(text("direction", "incoming or outgoing")), text("cursor", "nextCursor from the previous page")}, a.listIssuePages)
	add(s, "issue_create", "Create an issue", "Create an issue; the server assigns its key. "+markdownHelp, adds,
		[]param{orgID, projectID, title, status, kind, priority, description, parent,
			text("issueId", "optional UUIDv7 for the new issue: repeating the call with it creates nothing new")},
		a.createIssue)
	item := []param{text("clientId", "your own name for the item, echoed in results and errors"), title, status, kind, priority, description,
		text("parent", "key of an existing issue of the project to make this a sub-issue of (not another item of the batch)")}
	add(s, "issue_create_many", "Create many issues", "Create up to 100 issues in one project at once. All are created or "+
		"none: a refusal lists each refused item by index, with the valid statuses or types. Keys are returned in item "+
		"order. Give a batchId: if the reply is lost, repeat the same call with it and nothing new is created. "+markdownHelp, adds,
		[]param{orgID, projectID, required(param{name: "issues", schema: map[string]any{
			"type": "array", "minItems": 1, "maxItems": issues.MaxBatch, "items": objectSchema(item),
		}}), text("batchId", "optional new UUIDv7 naming this batch, for safe retries")}, a.createIssues)
	add(s, "issue_set_title", "Rename an issue", "Set an issue's title. The last write wins.", changes,
		[]param{orgID, key, title},
		func(ctx context.Context, c call, in struct {
			OrgID string `json:"orgId"`
			Key   string `json:"key"`
			Title string `json:"title"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdSetTitle, keyArgs{in.OrgID, in.Key}, map[string]any{"title": in.Title})
		})
	add(s, "issue_set_status", "Set an issue's status", "Move an issue to a status. The last write wins; an unknown status is "+
		"refused with the valid ones.", changes,
		[]param{orgID, key, required(text("status", "status name or id, from issue_list"))},
		func(ctx context.Context, c call, in struct {
			OrgID  string `json:"orgId"`
			Key    string `json:"key"`
			Status string `json:"status"`
		}) (any, error) {
			if in.Status == "" {
				return nil, badArguments("status must not be empty")
			}
			return a.issueCommand(ctx, c, issues.CmdSetStatus, keyArgs{in.OrgID, in.Key}, map[string]any{"status": in.Status})
		})
	add(s, "issue_set_type", "Set an issue's type", "Change an issue's type to another type of its project. The last write "+
		"wins; an unknown type is refused with the valid ones.", changes,
		[]param{orgID, key, required(text("type", "type name or id, from issue_list"))},
		func(ctx context.Context, c call, in struct {
			OrgID string `json:"orgId"`
			Key   string `json:"key"`
			Type  string `json:"type"`
		}) (any, error) {
			if in.Type == "" {
				return nil, badArguments("type must not be empty")
			}
			return a.issueCommand(ctx, c, issues.CmdSetType, keyArgs{in.OrgID, in.Key}, map[string]any{"type": in.Type})
		})
	add(s, "issue_set_priority", "Set an issue's priority", "Set an issue's priority: none, low, medium, high or urgent. "+
		"The last write wins.", changes,
		[]param{orgID, key, required(enum("priority", "none, low, medium, high or urgent", issues.Priorities))},
		func(ctx context.Context, c call, in struct {
			OrgID    string `json:"orgId"`
			Key      string `json:"key"`
			Priority string `json:"priority"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdSetPriority, keyArgs{in.OrgID, in.Key}, map[string]any{"priority": in.Priority})
		})
	add(s, "issue_set_assignee", "Assign an issue", "Assign an issue to a member of its project, by username (issue_list "+
		"lists the members), or unassign it with an empty assignee. The last write wins; someone who is not a member is "+
		"refused with the valid usernames.", changes,
		[]param{orgID, key, required(text("assignee", "the member's username; empty to unassign"))},
		func(ctx context.Context, c call, in struct {
			OrgID    string `json:"orgId"`
			Key      string `json:"key"`
			Assignee string `json:"assignee"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdSetAssignee, keyArgs{in.OrgID, in.Key}, map[string]any{"assignee": in.Assignee})
		})
	labelList := func(name, what string) param {
		return param{name: name, schema: map[string]any{"type": "array", "maxItems": issues.MaxLabelChange,
			"items": map[string]any{"type": "string"}, "description": what}}
	}
	add(s, "issue_change_labels", "Change an issue's labels", "Add and remove labels of an issue in one change, by "+
		"name or id (issue_list lists the project's labels). Labels not named stay as they are; removing one the issue "+
		"does not carry changes nothing. A label to add that is not one of the project's is refused with the valid ones.",
		changes, []param{orgID, key, labelList("add", "labels to add"), labelList("remove", "labels to remove")},
		func(ctx context.Context, c call, in struct {
			OrgID  string   `json:"orgId"`
			Key    string   `json:"key"`
			Add    []string `json:"add"`
			Remove []string `json:"remove"`
		}) (any, error) {
			if len(in.Add) == 0 && len(in.Remove) == 0 {
				return nil, badArguments("give labels to add or remove")
			}
			return a.issueCommand(ctx, c, issues.CmdChangeLabels, keyArgs{in.OrgID, in.Key},
				map[string]any{"add": in.Add, "remove": in.Remove})
		})
	add(s, "issue_set_due_date", "Set an issue's due date", "Set an issue's due date, a calendar date written "+
		"YYYY-MM-DD with no time, or clear it with an empty dueDate. The last write wins.", changes,
		[]param{orgID, key, required(text("dueDate", "YYYY-MM-DD; empty to clear"))},
		func(ctx context.Context, c call, in struct {
			OrgID   string `json:"orgId"`
			Key     string `json:"key"`
			DueDate string `json:"dueDate"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdSetDueDate, keyArgs{in.OrgID, in.Key}, map[string]any{"dueDate": in.DueDate})
		})
	add(s, "issue_set_parent", "Set an issue's parent", "Make an issue a sub-issue of another issue of the same project, "+
		"by key, or a top-level issue again with an empty parent. The last write wins. A parent in another project is refused "+
		"(parent_project), and so is the issue itself or one of its sub-issues at any depth (cycle).", changes,
		[]param{orgID, key, required(text("parent", "the parent issue's key; empty for none"))},
		func(ctx context.Context, c call, in struct {
			OrgID  string `json:"orgId"`
			Key    string `json:"key"`
			Parent string `json:"parent"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdSetParent, keyArgs{in.OrgID, in.Key}, map[string]any{"parent": in.Parent})
		})
	linkType := enum("type", "blocks, duplicates or relates: key blocks to, key duplicates to, key relates to to", links.LinkTypes)
	add(s, "issue_link", "Link two issues", "Link an issue to another issue with a type: blocks, duplicates or relates. "+
		"The other issue shows the inverse (is blocked by, is duplicated by, relates to). A self link is refused (self), "+
		"and so is a second link of the same type between the two issues (link_taken; either direction for relates).", adds,
		[]param{orgID, key, required(linkType), required(text("to", "the other issue's key"))}, a.linkIssues)
	add(s, "issue_unlink", "Unlink two issues", "Remove a typed link of an issue: by its linkId (from issue_get), or by "+
		"type and the other issue's key as key type to. Removing a link that does not exist changes nothing.", changes,
		[]param{orgID, key, text("linkId", "the link's id, from issue_get's links"),
			enum("type", "blocks, duplicates or relates, with to", links.LinkTypes), text("to", "the other issue's key, with type")},
		a.unlinkIssues)
	add(s, "issue_update_description", "Update an issue's description", "Replace an issue's whole description with Markdown. "+
		"Read the issue first and send its contentRevision: if it changed since, the answer is stale_revision with the "+
		"latest contentRevision and markdown. "+markdownHelp, changes,
		[]param{orgID, key, required(text("description", "the whole new description, as Markdown")),
			required(number("baseContentRevision", "the contentRevision your change is based on"))},
		func(ctx context.Context, c call, in struct {
			OrgID               string `json:"orgId"`
			Key                 string `json:"key"`
			Description         string `json:"description"`
			BaseContentRevision int64  `json:"baseContentRevision"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdUpdateDescription, keyArgs{in.OrgID, in.Key},
				map[string]any{"markdown": in.Description, "baseContentRevision": in.BaseContentRevision})
		})
	section := required(text("section", "the heading's block id, its text, or a path such as \"Goal > Scope\""))
	add(s, "issue_read_section", "Read a section of an issue", "Read one section of an issue's description (a heading "+
		"and everything under it) as Markdown, with the issue's contentRevision.", reads, []param{orgID, key, section},
		a.readIssueSection)
	add(s, "issue_update_section", "Update a section of an issue", "Replace one section of an issue's description (a "+
		"heading and everything under it) with Markdown, without resending the rest; every block outside the section is "+
		"kept exactly. The Markdown must start with the section's heading; empty Markdown deletes the section. A missing "+
		"section is added in the standard order (Problem, Goal, Steps to reproduce, Expected behaviour, Acceptance "+
		"criteria, Out of scope, Agent notes, Outcome), else at the end. Send the issue's contentRevision: if it changed "+
		"since, the answer is stale_revision with the latest contentRevision, the section and its markdown. "+markdownHelp,
		changes, []param{orgID, key, section,
			required(text("markdown", "the section's new Markdown, starting with its heading; empty to delete it")),
			required(number("baseContentRevision", "the contentRevision your change is based on"))},
		func(ctx context.Context, c call, in struct {
			OrgID               string `json:"orgId"`
			Key                 string `json:"key"`
			Section             string `json:"section"`
			Markdown            string `json:"markdown"`
			BaseContentRevision int64  `json:"baseContentRevision"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdUpdateDescriptionSection, keyArgs{in.OrgID, in.Key},
				map[string]any{"section": in.Section, "markdown": in.Markdown, "baseContentRevision": in.BaseContentRevision})
		})
	criterion := map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{
		"n":    map[string]any{"type": "integer", "minimum": 1, "description": "the item's number among the section's task items, from 1"},
		"text": map[string]any{"type": "string", "description": "the item's text (case and extra spaces ignored)"},
	}}
	add(s, "issue_check_criterion", "Tick criteria", "Tick (or, with checked false, untick) task items of an issue's "+
		"description, such as acceptance criteria, without resending it. Name each item by its number among the task "+
		"items of the section, in order, or by its text. The section is \"Acceptance criteria\" by default, or the whole "+
		"description when there is none. No contentRevision is needed: the latest description is changed and the last "+
		"write wins. Items already so change nothing; an unknown item is refused with the section's items.", changes,
		[]param{orgID, key,
			required(param{name: "items", schema: map[string]any{"type": "array", "minItems": 1, "maxItems": issues.MaxCriteria,
				"items": criterion, "description": "the items to set"}}),
			required(boolean("checked", "true to tick, false to untick")),
			text("section", "the section holding the items: a heading's block id, text or path")},
		func(ctx context.Context, c call, in struct {
			OrgID string `json:"orgId"`
			Key   string `json:"key"`
			Items []struct {
				N    int    `json:"n"`
				Text string `json:"text"`
			} `json:"items"`
			Checked bool   `json:"checked"`
			Section string `json:"section"`
		}) (any, error) {
			items := make([]map[string]any, len(in.Items))
			for k, it := range in.Items {
				items[k] = map[string]any{"n": it.N, "text": it.Text}
			}
			return a.issueCommand(ctx, c, issues.CmdCheckCriteria, keyArgs{in.OrgID, in.Key},
				map[string]any{"items": items, "checked": in.Checked, "section": in.Section})
		})
	pageID := required(text("pageId", "page id"))
	add(s, "issue_link_page", "Link an issue to a page", "Link an issue to a page without changing either's text. Linking "+
		"a linked pair changes nothing.", adds, []param{orgID, key, pageID}, a.linkIssue)
	add(s, "issue_unlink_page", "Unlink an issue from a page", "Remove an issue's link to a page. References written in the "+
		"text stay.", changes, []param{orgID, key, pageID}, a.unlinkIssue)
}
