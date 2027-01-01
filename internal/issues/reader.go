package issues

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Page sizes of the list queries (Conventions: Pagination).
const (
	DefaultPageSize = 200
	MaxPageSize     = 500
)

// Reader is the issues module's query interface for adapters. Every read is
// authorized with access (AD-4); a target the actor cannot read and a
// missing one both read as not found.
type Reader struct {
	store       Store
	preferences *settings.Reader
	criteria    *criteriaCache
}

// NewReader returns a Reader over s.
func NewReader(s Store, preferences ...*settings.Reader) *Reader {
	r := &Reader{store: s, criteria: &criteriaCache{}}
	if len(preferences) > 0 {
		r.preferences = preferences[0]
	}
	return r
}

func badCursor() error { return shared.Invalid("cursor", "cursor is not one this list returned") }

func pageSize(limit int) int {
	if limit <= 0 {
		return DefaultPageSize
	}
	return min(limit, MaxPageSize)
}

// ProjectList is one page of a workspace's projects.
type ProjectList struct {
	Projects   []Project `json:"projects"`
	NextCursor string    `json:"nextCursor,omitempty"`
}

// Projects lists the workspace's projects in creation order; false when the
// workspace is not readable. cursor is a previous page's NextCursor; a
// malformed one is `validation`.
func (r *Reader) Projects(ctx context.Context, a access.Actor, orgID, workspaceID, cursor string, limit int) (ProjectList, bool, error) {
	if cursor != "" && !shared.IsUUIDv7(cursor) {
		return ProjectList{}, false, badCursor()
	}
	ws := access.Target{Kind: "workspace", ID: workspaceID, OrgID: orgID}
	if !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(workspaceID) || !access.Visible(a, ws) {
		return ProjectList{}, false, nil
	}
	// A reader of the workspace sees every project; someone with a role on
	// one project only sees the projects they can read (AD-4).
	whole := access.CanRead(a, ws)
	live, err := r.store.WorkspaceLive(ctx, orgID, workspaceID)
	if err != nil || !live {
		return ProjectList{}, false, err
	}
	n := pageSize(limit)
	// Filter before paginating, so a page is full and its cursor never
	// names a project the actor cannot read.
	var ps []Project
	after := cursor
	for len(ps) <= n {
		batch, err := r.store.Projects(ctx, orgID, workspaceID, after, n+1)
		if err != nil {
			return ProjectList{}, false, err
		}
		for _, p := range batch {
			if whole || access.CanRead(a, access.Target{Kind: KindProject, ID: p.ID, OrgID: orgID}) {
				ps = append(ps, p)
			}
		}
		if len(batch) <= n {
			break
		}
		after = batch[len(batch)-1].ID
	}
	out := ProjectList{Projects: ps}
	if len(ps) > n {
		out.Projects = ps[:n]
		out.NextCursor = ps[n-1].ID
	}
	if out.Projects == nil {
		out.Projects = []Project{}
	}
	return out, true, nil
}

// IssueList is one page of a project's issues, filtered and sorted as
// asked, with the project, its statuses, types, labels and members, and
// (when grouped) the count per group over the whole filtered list.
type IssueList struct {
	Project  Project     `json:"project"`
	Statuses []Status    `json:"statuses"`
	Types    []IssueType `json:"types"`
	Labels   []Label     `json:"labels"`
	Members  []Member    `json:"members"`
	// DeactivatedMembers hold a role here too, but their accounts are
	// deactivated: they are named and filtered by, never offered.
	DeactivatedMembers []Member `json:"deactivatedMembers,omitempty"`
	// Attributes are the custom attributes that apply to the project.
	Attributes []AttributeDef `json:"attributes"`
	Issues     []Issue        `json:"issues"`
	// Parents are the live parents of this page's sub-issues that aren't on
	// the page themselves, so a row can name its parent wherever that is.
	Parents    []IssueSummary `json:"parents,omitempty"`
	Groups     []GroupCount   `json:"groups,omitempty"`
	NextCursor string         `json:"nextCursor,omitempty"`
	// DoneThisWeek is as in ListOverview. Only ScreenIssues fills it.
	DoneThisWeek int64 `json:"doneThisWeek"`
	// cursors[k] continues the list after Issues[k].
	cursors []string
}

// CursorAfter is the cursor that continues the list after Issues[k], for
// callers that stop a page early.
func (l IssueList) CursorAfter(k int) string {
	if k < 0 || k >= len(l.cursors) {
		return ""
	}
	return l.cursors[k]
}

// Issues lists a project's issues that match q, in q's order; false when the
// project is not readable. An unknown filter, sort or group value is
// `validation` with its reason and the valid values; a cursor from another
// order is `validation` reason cursor.
func (r *Reader) Issues(ctx context.Context, a access.Actor, orgID, projectID string, q ListQuery, cursor string, limit int) (IssueList, bool, error) {
	// The order and the cursor are checked before anything is read.
	sort, desc, err := q.sortSpec()
	if err != nil {
		return IssueList{}, false, err
	}
	if _, _, err := readCursor(cursor, sort, desc); err != nil {
		return IssueList{}, false, err
	}
	if !canReadProject(a, orgID, projectID) {
		return IssueList{}, false, nil
	}
	out, ok, err := r.projectParts(ctx, orgID, projectID)
	if err != nil || !ok {
		return IssueList{}, false, err
	}
	f, group, err := q.resolve(out, cursor, now())
	if err != nil {
		return IssueList{}, false, err
	}
	n := pageSize(limit)
	is, keys, err := r.store.Issues(ctx, orgID, projectID, f, n+1)
	if err != nil {
		return IssueList{}, false, err
	}
	out.Issues = is
	if len(is) > n {
		out.Issues = is[:n]
	}
	out.cursors = make([]string, len(out.Issues))
	for k, i := range out.Issues {
		out.cursors[k] = cursorOf(f.Sort, f.Desc, keys[k], i.Number)
	}
	if len(is) > n {
		out.NextCursor = out.cursors[n-1]
	}
	if out.Issues == nil {
		out.Issues = []Issue{}
	}
	if group != "" {
		counts, err := r.store.IssueGroups(ctx, orgID, projectID, f, group)
		if err != nil {
			return IssueList{}, false, err
		}
		out.Groups = orderGroups(group, out, counts)
	}
	if err := r.nameAssignees(ctx, out.Members, out.Issues); err != nil {
		return IssueList{}, false, err
	}
	if out.Parents, err = r.parentsElsewhere(ctx, orgID, out.Issues); err != nil {
		return IssueList{}, false, err
	}
	return out, true, nil
}

// canReadProject reports whether the actor may read the project's issues.
func canReadProject(a access.Actor, orgID, projectID string) bool {
	return shared.IsUUIDv7(orgID) && shared.IsUUIDv7(projectID) &&
		access.CanRead(a, access.Target{Kind: KindProject, ID: projectID, OrgID: orgID})
}

// parentsElsewhere summarizes the parents of the issues that are not among
// the issues themselves. A parent is in the same project: readable when its
// sub-issue is.
func (r *Reader) parentsElsewhere(ctx context.Context, orgID string, is []Issue) ([]IssueSummary, error) {
	seen := make(map[string]bool, len(is))
	for _, i := range is {
		seen[i.ID] = true
	}
	var ids []string
	for _, i := range is {
		if i.ParentID != "" && !seen[i.ParentID] {
			seen[i.ParentID] = true
			ids = append(ids, i.ParentID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	return r.store.IssueSummaries(ctx, orgID, ids)
}

// nameAssignees fills AssigneeName from the members, and for assignees who
// are no longer members, from their accounts, with AssigneeDeactivated.
func (r *Reader) nameAssignees(ctx context.Context, members []Member, is []Issue) error {
	names := make(map[string]string, len(members))
	for _, m := range members {
		names[m.UserID] = m.Username
	}
	var missing []string
	var gone map[string]bool
	for _, i := range is {
		if _, ok := names[i.AssigneeID]; i.AssigneeID != "" && !ok {
			missing = append(missing, i.AssigneeID)
		}
	}
	if len(missing) > 0 {
		more, err := r.store.Usernames(ctx, missing)
		if err != nil {
			return err
		}
		for id, n := range more {
			names[id] = n
		}
		if gone, err = r.store.Deactivated(ctx, missing); err != nil {
			return err
		}
	}
	for k := range is {
		is[k].AssigneeName, is[k].AssigneeDeactivated = names[is[k].AssigneeID], gone[is[k].AssigneeID]
	}
	return nil
}

func (r *Reader) projectParts(ctx context.Context, orgID, projectID string) (IssueList, bool, error) {
	p, ok, err := r.store.Project(ctx, orgID, projectID)
	if err != nil || !ok {
		return IssueList{}, false, err
	}
	st, err := r.store.Statuses(ctx, orgID, projectID)
	if err != nil {
		return IssueList{}, false, err
	}
	ty, err := r.store.Types(ctx, orgID, projectID)
	if err != nil {
		return IssueList{}, false, err
	}
	lb, err := r.store.Labels(ctx, orgID, projectID)
	if err != nil {
		return IssueList{}, false, err
	}
	mb, err := r.store.ProjectMembers(ctx, orgID, p.WorkspaceID, projectID)
	if err != nil {
		return IssueList{}, false, err
	}
	if mb == nil {
		mb = []Member{}
	}
	gone, err := r.store.DeactivatedMembers(ctx, orgID, p.WorkspaceID, projectID)
	if err != nil {
		return IssueList{}, false, err
	}
	defs, err := r.store.AttributeDefs(ctx, orgID)
	if err != nil {
		return IssueList{}, false, err
	}
	return IssueList{Project: p, Statuses: st, Types: ty, Labels: lb, Members: mb, DeactivatedMembers: gone,
		Attributes: Applicable(defs, p.WorkspaceID)}, true, nil
}

// IssueView is one issue with its description, its project, and the
// project's statuses, types, labels and members.
type IssueView struct {
	Issue    IssueDetail `json:"issue"`
	Project  Project     `json:"project"`
	Statuses []Status    `json:"statuses"`
	Types    []IssueType `json:"types"`
	Labels   []Label     `json:"labels"`
	Members  []Member    `json:"members"`
	// DeactivatedMembers hold a role here too, but their accounts are
	// deactivated: they are named and filtered by, never offered.
	DeactivatedMembers []Member `json:"deactivatedMembers,omitempty"`
	// Attributes are the custom attributes that apply to the project.
	Attributes []AttributeDef `json:"attributes"`
	// Parent is the issue's parent (nil for a top-level issue), and
	// SubIssues its live sub-issues by number (FR-42).
	Parent    *IssueSummary  `json:"parent"`
	SubIssues []IssueSummary `json:"subIssues"`
	// IntoStatus says who put the issue in its status, and when. Only the web
	// app's read fills it, from the activity.
	IntoStatus *IntoStatus `json:"intoStatus,omitempty"`
}

// IntoStatus is the change that put an issue in its status.
type IntoStatus struct {
	At         time.Time `json:"at"`
	ActorLabel string    `json:"actorLabel"`
	ActorKind  string    `json:"actorKind"`
	Client     string    `json:"client"`
}

// IssueByKey reads one issue by its PREFIX-N key, case-insensitively;
// false when it does not exist or is not readable.
func (r *Reader) IssueByKey(ctx context.Context, a access.Actor, orgID, key string) (IssueView, bool, error) {
	prefix, number, ok := ParseKey(key)
	if !ok || !shared.IsUUIDv7(orgID) {
		return IssueView{}, false, nil
	}
	p, ok, err := r.store.ProjectByPrefix(ctx, orgID, prefix)
	if err != nil || !ok {
		return IssueView{}, false, err
	}
	if !access.CanRead(a, access.Target{Kind: KindProject, ID: p.ID, OrgID: orgID}) {
		return IssueView{}, false, nil
	}
	i, ok, err := r.store.IssueByNumber(ctx, orgID, p.ID, number)
	if err == nil && !ok {
		var unitID string
		if unitID, err = r.store.IssueTrashed(ctx, orgID, p.ID, number); err == nil && unitID != "" {
			err = shared.Trashed(KindIssue, p.WorkspaceID, unitID)
		}
	}
	if err != nil || !ok {
		return IssueView{}, false, err
	}
	if !access.CanRead(a, access.Target{Kind: KindIssue, ID: i.ID, OrgID: orgID}) {
		return IssueView{}, false, nil
	}
	if err := shared.CheckChoices(ctx, i.ChoicesDone, i.Description); err != nil {
		return IssueView{}, false, err
	}
	parts, ok, err := r.projectParts(ctx, orgID, p.ID)
	if err != nil || !ok {
		return IssueView{}, false, err
	}
	one := []Issue{i.Issue}
	if err := r.nameAssignees(ctx, parts.Members, one); err != nil {
		return IssueView{}, false, err
	}
	i.Issue = one[0]
	view := IssueView{Issue: i, Project: parts.Project, Statuses: parts.Statuses, Types: parts.Types, Labels: parts.Labels,
		Members: parts.Members, DeactivatedMembers: parts.DeactivatedMembers, Attributes: parts.Attributes, SubIssues: []IssueSummary{}}
	if err := r.addRelatives(ctx, orgID, &view); err != nil {
		return IssueView{}, false, err
	}
	return view, true, nil
}

// addRelatives fills in the parent and the sub-issues. They are in the same
// project: readable when the issue is.
func (r *Reader) addRelatives(ctx context.Context, orgID string, view *IssueView) error {
	if view.Issue.ParentID != "" {
		parent, ok, err := r.store.IssueByID(ctx, orgID, view.Issue.ParentID)
		if err != nil {
			return err
		}
		if ok {
			s := parent.Summary()
			view.Parent = &s
		}
	}
	subs, err := r.store.SubIssues(ctx, orgID, view.Issue.ID)
	if err != nil {
		return err
	}
	for _, s := range subs {
		view.SubIssues = append(view.SubIssues, s.Summary())
	}
	return nil
}

// IssueText is one issue with its description as canonical Markdown.
type IssueText struct {
	IssueView
	Markdown string
}

// IssueMarkdown is IssueByKey with the description as Markdown (AD-8).
func (r *Reader) IssueMarkdown(ctx context.Context, a access.Actor, orgID, key string) (IssueText, bool, error) {
	v, ok, err := r.IssueByKey(ctx, a, orgID, key)
	if err != nil || !ok {
		return IssueText{}, false, err
	}
	release, err := doc.AcquireValidation(ctx, len(v.Issue.Description))
	if err != nil {
		return IssueText{}, false, err
	}
	defer release()
	md, err := shared.ToMarkdown(v.Issue.Description)
	if err != nil {
		return IssueText{}, false, err
	}
	return IssueText{IssueView: v, Markdown: md}, true, nil
}

// SectionText is one section of an issue's description as Markdown, with the
// issue's contentRevision.
type SectionText struct {
	IssueID         string      `json:"issueId"`
	Key             string      `json:"key"`
	ContentRevision int64       `json:"contentRevision"`
	Section         doc.Section `json:"section"`
	Markdown        string      `json:"markdown"`
}

// DescriptionSection reads the section of an issue's description that ref
// names (AD-31: a heading's block id, text or path); false when the issue is
// not readable. No match or more than one is `validation` listing
// candidates.
func (r *Reader) DescriptionSection(ctx context.Context, a access.Actor, orgID, key, ref string) (SectionText, bool, error) {
	v, ok, err := r.IssueByKey(ctx, a, orgID, key)
	if err != nil || !ok {
		return SectionText{}, false, err
	}
	release, err := doc.AcquireValidation(ctx, len(v.Issue.Description))
	if err != nil {
		return SectionText{}, false, err
	}
	defer release()
	d, err := doc.ParseJSON(v.Issue.Description)
	if err != nil {
		return SectionText{}, false, err
	}
	s, blocks, err := doc.ResolveSection(d, ref)
	if err != nil {
		return SectionText{}, false, markdownError(err)
	}
	return SectionText{
		IssueID: v.Issue.ID, Key: v.Issue.Key, ContentRevision: v.Issue.ContentRevision, Section: s,
		Markdown: doc.ToMarkdown(&doc.Doc{SchemaVersion: doc.SchemaVersion, Content: blocks}),
	}, true, nil
}

// AttributeList is the custom attributes of a level: an org's own, or a
// workspace's with the org's it inherits; Used is how many apply, at most,
// to one project under the level, against Limit.
type AttributeList struct {
	Attributes []AttributeDef `json:"attributes"`
	Used       int            `json:"used"`
	Limit      int            `json:"limit"`
}

// Attributes lists the custom attributes of the org (workspaceID "") or of a
// workspace; false when the level is not visible to the actor.
func (r *Reader) Attributes(ctx context.Context, a access.Actor, orgID, workspaceID string) (AttributeList, bool, error) {
	if !shared.IsUUIDv7(orgID) {
		return AttributeList{}, false, nil
	}
	level, scope := LevelOrg, orgID
	t := access.Target{Kind: "org", ID: orgID, OrgID: orgID}
	if workspaceID != "" {
		if !shared.IsUUIDv7(workspaceID) {
			return AttributeList{}, false, nil
		}
		level, scope = LevelWorkspace, workspaceID
		t = access.Target{Kind: "workspace", ID: workspaceID, OrgID: orgID}
	}
	if !access.Visible(a, t) {
		return AttributeList{}, false, nil
	}
	if workspaceID != "" {
		if live, err := r.store.WorkspaceLive(ctx, orgID, workspaceID); err != nil || !live {
			return AttributeList{}, false, err
		}
	}
	defs, err := r.store.AttributeDefs(ctx, orgID)
	if err != nil {
		return AttributeList{}, false, err
	}
	out := AttributeList{Attributes: []AttributeDef{}, Used: applying(defs, level, scope), Limit: MaxAttributes}
	if level == LevelWorkspace {
		out.Attributes = Applicable(defs, workspaceID)
	} else {
		for _, d := range defs {
			if d.Level == LevelOrg {
				out.Attributes = append(out.Attributes, d)
			}
		}
	}
	return out, true, nil
}
