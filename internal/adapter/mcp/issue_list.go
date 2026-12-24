package mcp

import (
	"context"
	"strconv"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// issue_list and issue_today.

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
		var err error
		if before, err = resumeIssues(in, order); err != nil {
			return nil, err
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
	out := newIssueListing(l)
	out.addIssues(l, issueCursor{Project: in.ProjectID, Sort: order})
	return out, nil
}

// resumeIssues is where the list goes on, from a cursor given for the same
// project and order.
func resumeIssues(in issueListArgs, order string) (string, error) {
	var cur issueCursor
	if err := readCursor(in.Cursor, &cur); err != nil {
		return "", err
	}
	if cur.Project != in.ProjectID || cur.Before <= 0 || cur.Sort != order {
		return "", staleCursor()
	}
	if cur.After == "" {
		// Cursors of newest first from before sorting existed.
		return strconv.FormatInt(cur.Before, 10), nil
	}
	return cur.After, nil
}

// newIssueListing is a listing's project, with its lists and the groups
// asked for, without the issues.
func newIssueListing(l issues.IssueList) issueListing {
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
	return out
}

// addIssues adds the issues that fit the page, and the cursor to the rest:
// next, once it says after which issue.
func (out *issueListing) addIssues(l issues.IssueList, next issueCursor) {
	page := budget{limit: listBudget}
	more := l.NextCursor != ""
	for k, i := range l.Issues {
		e := newIssueEntry(i, l.Statuses, l.Types, l.Labels)
		nameCustom(&e, i, l.Attributes, l.Members)
		if !page.take(e) {
			more = true
			break
		}
		out.Issues = append(out.Issues, e)
		next.Before, next.After = i.Number, l.CursorAfter(k)
	}
	if more {
		out.NextCursor = encodeCursor(next)
	}
}

// filterParam is a list of values, of which an issue matches any.
func filterParam(name, what string) param {
	return param{name: name, schema: map[string]any{"type": "array", "items": map[string]any{"type": "string"},
		"description": what + "; an issue matches any of them"}}
}

func (a *adapter) addIssueListTool(s *sdk.Server) {
	add(s, "issue_list", "List issues", "List one project's issues, newest first unless sorted, with the project's statuses, "+
		"types, labels and members (the usernames its issues may be assigned to). Filters combine: an issue must pass "+
		"every filter given. With group, groups counts the whole filtered list per value. An unknown value is refused "+
		"with the valid ones. Paginated by nextCursor (keep the same filters and sort).", reads,
		[]param{orgIDParam, projectIDParam, cursorParam,
			filterParam("status", "status names or ids"), filterParam("type", "type names or ids"),
			filterParam("assignee", "usernames, or none for unassigned"), filterParam("priority", "priorities: none, low, medium, high, urgent"),
			filterParam("label", "label names or ids, or none for issues without a label"),
			filterParam("due", "due dates: overdue, today, week (the next 7 days), none or any"),
			text("text", "text the title contains, case ignored"),
			enum("sort", "number (default), title, status, type, priority, assignee, due, created, updated or manual (the order people give the issues by hand, first to last)", issues.SortFields),
			enum("dir", "asc or desc; by default newest first for number, created and updated, urgent first for priority, else ascending", []string{"asc", "desc"}),
			enum("group", "count the filtered issues per status, type, assignee, priority or label", issues.GroupFields),
			text("today", "your local date, YYYY-MM-DD, for the due filters; by default today in UTC")},
		a.listIssues)
}

func (a *adapter) listToday(ctx context.Context, c call, in struct {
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
}

func (a *adapter) addIssueTodayTool(s *sdk.Server) {
	add(s, "issue_today", "List today's issues", "List your open assigned issues due today or overdue in accessible projects. Omit workspaceId for all workspaces. Follow nextCursor with the same scope.", reads,
		[]param{orgIDParam, text("workspaceId", "optional workspace id"), text("cursor", "nextCursor from the previous page")},
		a.listToday)
}
