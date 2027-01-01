package issues

import (
	"context"
	"slices"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Layouts of a project's issues. The list puts sub-issues under their
// parent, so the two take different orders from the same view.
const (
	LayoutList  = "list"
	LayoutBoard = "board"
)

// Layouts lists the layouts.
var Layouts = []string{LayoutList, LayoutBoard}

// OverviewQuery is a view of a project's issues, and what to say about it.
type OverviewQuery struct {
	ListQuery
	// Layout is one of Layouts ("" is the list).
	Layout string
	// IssueID is the issue to place in the view, "" for none.
	IssueID string
}

// ListOverview is what a screen says about a view without loading its
// issues: how many there are, and where one of them stands.
type ListOverview struct {
	// Open is the project's open issues, whatever the view leaves out.
	Open int64 `json:"open"`
	// DoneThisWeek is the project's issues finished in the last DoneWeek.
	DoneThisWeek int64 `json:"doneThisWeek"`
	// Total is the issues in the view, each counted once.
	Total int `json:"total"`
	// Groups is the count per group, as on the list's pages.
	Groups []GroupCount `json:"groups,omitempty"`
	// Position is the issue's place in the view, from 1. It is 0 for an issue
	// that isn't in the view, and Next is then the view's first issue.
	Position int           `json:"position"`
	Previous *IssueSummary `json:"previous"`
	Next     *IssueSummary `json:"next"`
}

// OrderedIssue is as much of an issue as its place in a view depends on.
type OrderedIssue struct {
	ID       string
	ParentID string
	// Groups is the issue's values of the grouped field: one, or one for each
	// of its labels; "" is no assignee or no label. Nil without grouping.
	Groups []string
}

// OrderStore reads the whole order of a view.
type OrderStore interface {
	// IssueOrder is every issue that passes the filter (After ignored), in its
	// sort order, with its values of the group field ("" for no grouping).
	IssueOrder(ctx context.Context, orgID, projectID string, f IssueFilter, group string) ([]OrderedIssue, error)
}

// Overview answers q for a project; false when the project is not readable.
// The order is the one the web app shows: the view's groups one after the
// other and, in the list, each sub-issue under its parent when both are in
// the same group (web/src/data/issueNesting.ts).
func (r *Reader) Overview(ctx context.Context, a access.Actor, orgID, projectID string, q OverviewQuery) (ListOverview, bool, error) {
	layout := q.Layout
	if layout == "" {
		layout = LayoutList
	}
	if !slices.Contains(Layouts, layout) {
		return ListOverview{}, false, shared.Invalid("layout", "layout %q is not one of %s", q.Layout, strings.Join(Layouts, ", "))
	}
	if !canReadProject(a, orgID, projectID) {
		return ListOverview{}, false, nil
	}
	parts, ok, err := r.projectParts(ctx, orgID, projectID)
	if err != nil || !ok {
		return ListOverview{}, false, err
	}
	f, group, err := q.resolve(parts, "", now())
	if err != nil {
		return ListOverview{}, false, err
	}
	rows, err := r.store.IssueOrder(ctx, orgID, projectID, f, group)
	if err != nil {
		return ListOverview{}, false, err
	}
	done, err := r.store.DoneSince(ctx, orgID, projectID, now().Add(-DoneWeek))
	if err != nil {
		return ListOverview{}, false, err
	}
	out := ListOverview{Open: parts.Project.OpenCount, DoneThisWeek: done, Total: len(rows)}
	if group != "" {
		out.Groups = orderGroups(group, parts, countGroups(rows))
	}
	if q.IssueID == "" {
		return out, true, nil
	}
	values, err := r.shownGroups(ctx, group, parts, out.Groups)
	if err != nil {
		return ListOverview{}, false, err
	}
	err = r.place(ctx, orgID, &out, shownOrder(rows, values, layout == LayoutList), q.IssueID)
	return out, err == nil, err
}

// place fills in where the issue stands in order, and its neighbours.
func (r *Reader) place(ctx context.Context, orgID string, out *ListOverview, order []string, issueID string) error {
	at := slices.Index(order, issueID)
	out.Position = at + 1
	var previous, next string
	if at > 0 {
		previous = order[at-1]
	}
	if at+1 < len(order) {
		next = order[at+1]
	}
	var ids []string
	for _, id := range []string{previous, next} {
		if id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	near, err := r.store.IssueSummaries(ctx, orgID, ids)
	if err != nil {
		return err
	}
	for k := range near {
		switch near[k].ID {
		case previous:
			out.Previous = &near[k]
		case next:
			out.Next = &near[k]
		}
	}
	return nil
}

func countGroups(rows []OrderedIssue) map[string]int {
	counts := map[string]int{}
	for _, i := range rows {
		for _, v := range i.Groups {
			counts[v]++
		}
	}
	return counts
}

// shownGroups is the values of the groups from top to bottom. Assignees who
// left the project come by name here, after its members.
func (r *Reader) shownGroups(ctx context.Context, group string, parts IssueList, groups []GroupCount) ([]string, error) {
	values := make([]string, len(groups))
	for k, g := range groups {
		values[k] = g.Value
	}
	if group != GroupAssignee || len(values) <= len(parts.Members)+1 {
		return values, nil
	}
	left := values[len(parts.Members) : len(values)-1] // the last is no assignee
	names, err := r.store.Usernames(ctx, left)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(left, func(a, b string) int {
		return strings.Compare(strings.ToLower(names[a]), strings.ToLower(names[b]))
	})
	return values, nil
}

// shownOrder is the ids of rows as a screen shows them: group after group
// (all rows together when there are none), each issue where it comes first.
func shownOrder(rows []OrderedIssue, groups []string, nested bool) []string {
	byGroup := map[string][]OrderedIssue{}
	if len(groups) == 0 {
		groups, byGroup[""] = []string{""}, rows
	}
	for _, i := range rows {
		for _, v := range i.Groups {
			byGroup[v] = append(byGroup[v], i)
		}
	}
	out := make([]string, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, v := range groups {
		in := byGroup[v]
		if nested {
			in = nest(in)
		}
		for _, i := range in {
			if !seen[i.ID] {
				seen[i.ID] = true
				out = append(out, i.ID)
			}
		}
	}
	return out
}

// nest moves each sub-issue of one group under its parent, when that is in
// the group too. The issues under one parent keep their order.
func nest(rows []OrderedIssue) []OrderedIssue {
	here := make(map[string]bool, len(rows))
	for _, i := range rows {
		here[i.ID] = true
	}
	under := map[string][]OrderedIssue{}
	for _, i := range rows {
		if here[i.ParentID] {
			under[i.ParentID] = append(under[i.ParentID], i)
		}
	}
	out := make([]OrderedIssue, 0, len(rows))
	var add func(i OrderedIssue)
	add = func(i OrderedIssue) {
		out = append(out, i)
		for _, c := range under[i.ID] {
			add(c)
		}
	}
	for _, i := range rows {
		if !here[i.ParentID] {
			add(i)
		}
	}
	return out
}
