package mcp

import (
	"context"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// issue_get: an issue with everything around it.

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
	// ChoicesDone says who finished choosing in the description's choice lists.
	ChoicesDone *pipeline.ChoicesDone `json:"choicesDone"`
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

func (a *adapter) getIssue(ctx context.Context, c call, in keyArgs) (any, error) {
	actor := c.token.Actor(c.client, c.agent)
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
	tags, err := a.kb.PageTags(ctx, actor, in.OrgID, linkedPageIDs(slices.Concat(l.Outgoing, l.Incoming)))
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
		ChoicesDone: v.Issue.ChoicesDone,
		Attributes:  attributeEntries(v.Attributes),
		SubIssues:   []issueRef{},
		Links:       []typedLink{},
		LinkedPages: linkedPages{Truncated: l.Truncated},
	}
	nameCustom(&out.issueEntry, v.Issue.Issue, v.Attributes, slices.Concat(v.Members, v.DeactivatedMembers))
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
			e := newLinkedPage(p, tags[p.ID])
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

func (a *adapter) addIssueGetTool(s *sdk.Server) {
	add(s, "issue_get", "Read an issue", "Read an issue by its key: its description as Markdown, revision, contentRevision, "+
		"its claim (who works on it, null for nobody), its parent and sub-issues (with their status), its typed links to other issues and its linked pages. If "+
		"linkedPages is truncated, use issue_list_linked_pages for complete traversal. "+choicesDoneHelp, reads, []param{orgIDParam, keyParam}, a.getIssue)
}
