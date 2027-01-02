package issues

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

type TodayWorkspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TodayItem is an issue on Today with what a row shows around it.
type TodayItem struct {
	Workspace TodayWorkspace `json:"workspace"`
	Project   Project        `json:"project"`
	Statuses  []Status       `json:"statuses"`
	Issue     Issue          `json:"issue"`
	// Since is when the issue came into its status; only under Needs you.
	Since *time.Time `json:"since,omitempty"`
}

// TodayDone is an issue the user finished today, as Today's last line names it.
type TodayDone struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

// TodayList is the Today read. Each issue is in one group: due (Items) first,
// then NeedsYou, then AgentsAtWork, then Changed. Without a cursor it has the
// first page of every group. A group's cursor continues that group alone, and
// the others are null then.
type TodayList struct {
	Today       string `json:"today"`
	TimeZone    string `json:"timeZone"`
	UTCFallback bool   `json:"utcFallback"`
	DoneToday   int    `json:"doneToday"`
	// LastDone is the latest of the issues DoneToday counts, null when it is 0.
	LastDone     *TodayDone `json:"lastDone"`
	RolloverInMs int64      `json:"rolloverInMs"`
	// DueCount is the number of due issues, on this page or not.
	DueCount int `json:"dueCount"`
	// Items are the user's own open issues due today or earlier.
	Items      []TodayItem `json:"items"`
	NextCursor string      `json:"nextCursor,omitempty"`
	// NeedsYou are the issues in a status that waits for a person, newest
	// first: the user's own, and unassigned ones of projects they can edit.
	NeedsYou *TodayIssues `json:"needsYou"`
	// AgentsAtWork are the claimed issues, the newest claim first. A person
	// may hold a claim too: issue.claim says who does.
	AgentsAtWork *TodayIssues  `json:"agentsAtWork"`
	Changed      *TodayChanges `json:"changed"`

	places todayPlaces
}

// CursorAfter resumes after item k when an adapter cuts a page to a byte budget.
func (l TodayList) CursorAfter(k int) string {
	if k < 0 {
		return ""
	}
	return l.places.after(k + 1)
}

// TodayIssues is one page of a group of issues.
type TodayIssues struct {
	// Count is the number of issues in the group, on this page or not.
	Count      int         `json:"count"`
	Items      []TodayItem `json:"items"`
	NextCursor string      `json:"nextCursor,omitempty"`
	places     todayPlaces
}

// Cut keeps the first k items, and a cursor to the rest.
func (l *TodayIssues) Cut(k int) { l.Items, l.NextCursor = l.Items[:k], l.places.after(k) }

// TodayChanges is one page of Changed since you last looked: the pages and
// issues that someone else, or an agent, changed since then, newest first.
type TodayChanges struct {
	// Since is when the user last looked; the earliest of the workspaces when
	// they looked at different times.
	Since time.Time `json:"since"`
	Count int       `json:"count"`
	// Partial says that there were too many changes to read them all: Count
	// and the items' changes then cover only the newest.
	Partial    bool          `json:"partial"`
	Items      []TodayChange `json:"items"`
	NextCursor string        `json:"nextCursor,omitempty"`
	places     todayPlaces
}

// Cut keeps the first k items, and a cursor to the rest.
func (l *TodayChanges) Cut(k int) { l.Items, l.NextCursor = l.Items[:k], l.places.after(k) }

// TodayChange is a changed page or issue, with its newest change.
type TodayChange struct {
	// ItemKind is page or issue.
	ItemKind  string         `json:"itemKind"`
	ItemID    string         `json:"itemId"`
	ItemName  string         `json:"itemName"`
	Workspace TodayWorkspace `json:"workspace"`
	// Issue is the issue as the other groups show one; null for a page.
	Issue *TodayItem `json:"issue"`
	// Changes is how many times others changed the item since then.
	Changes int             `json:"changes"`
	Last    TodayLastChange `json:"last"`
}

// TodayLastChange is an item's newest change: who, with which client, and what.
type TodayLastChange struct {
	At            time.Time `json:"at"`
	ActorID       string    `json:"actorId"`
	ActorLabel    string    `json:"actorLabel"`
	ActorKind     string    `json:"actorKind"`
	Client        string    `json:"client"`
	Command       string    `json:"command"`
	Action        string    `json:"action"`
	ChangedFields []string  `json:"changedFields"`
	// Changes has how many acceptance criteria were ticked before and after
	// (FieldCriteria), and no other value.
	Changes []pipeline.FieldChange `json:"changes,omitempty"`
}

// ItemPage is the item kind of a page, as the activity names it.
const ItemPage = "page"

// TodayHistory reads the activity that Today needs, for the actor who reads
// Today. The adapters give history's reader, which applies the activity
// access rule (issues does not import history). A nil function reads nothing.
type TodayHistory struct {
	// Changed lists the workspace's live pages and issues that anyone but the
	// user in person changed after since; partial as in TodayChanges. It
	// leaves Workspace and Issue empty.
	Changed func(ctx context.Context, workspaceID string, since time.Time) (items []TodayChange, partial bool, err error)
	// StatusSince is when each of the project's issues last changed status;
	// one that never did is left out.
	StatusSince func(ctx context.Context, projectID string, issueIDs []string) (map[string]time.Time, error)
}

// TodayStore is what Today reads of the organization.
type TodayStore interface {
	// Workspaces lists live workspaces of the organization.
	Workspaces(ctx context.Context, orgID string) ([]TodayWorkspace, error)
	// DoneToday counts the user's live issues of the projects completed from
	// start until end, and names the latest; nil when there are none.
	DoneToday(ctx context.Context, orgID string, projectIDs []string, userID string, start, end time.Time) (int, *TodayDone, error)
	// TodayIssues finds the live, open issues of the projects that are the
	// user's and due by the date, or in a status that waits for a person, or
	// claimed.
	TodayIssues(ctx context.Context, orgID string, projectIDs []string, userID, date string) ([]TodayIssue, error)
	// IssuesByID reads the live issues among ids, in no order.
	IssuesByID(ctx context.Context, orgID string, ids []string) ([]Issue, error)
	// TodayVisits reads the user's visits by workspace id.
	TodayVisits(ctx context.Context, orgID, userID string) (map[string]TodayVisit, error)
}

// TodayIssue is what decides an open issue's group.
type TodayIssue struct {
	ID, ProjectID, AssigneeID, DueDate string
	// Waits is whether the issue's status waits for a person.
	Waits bool
	// StatusSince is the last change of status category, or the creation.
	StatusSince time.Time
	ClaimedAt   *time.Time
}

func calendarDate(at time.Time, zone string) (string, error) {
	if zone == "" {
		zone = "UTC"
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return "", err
	}
	return at.In(loc).Format(time.DateOnly), nil
}

// localDay is a calendar day in a time zone, from start up to end.
type localDay struct {
	date       string
	start, end time.Time
}

func dayAt(at time.Time, zone string) (localDay, error) {
	date, err := calendarDate(at, zone)
	if err != nil {
		return localDay{}, err
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return localDay{}, err
	}
	local := at.In(loc)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	return localDay{date: date, start: start, end: start.AddDate(0, 0, 1)}, nil
}

// Today reads the groups of Today for the actor, from the workspace or, when
// workspaceID is "", from every one they can see; false when they can't see
// it. It never records a visit: OpenToday does.
func (r *Reader) Today(ctx context.Context, a access.Actor, orgID, workspaceID, cursor string, limit int, h TodayHistory) (TodayList, bool, error) {
	if a.IsAnonymous() || a.UserID == "" || !shared.IsUUIDv7(orgID) || !access.Visible(a, access.Target{Kind: "org", ID: orgID, OrgID: orgID}) {
		return TodayList{}, false, nil
	}
	zone, fallback := "UTC", true
	if r.preferences != nil {
		var err error
		zone, fallback, err = r.preferences.TimeZone(ctx, a)
		if err != nil {
			return TodayList{}, false, err
		}
	}
	day, err := dayAt(now(), zone)
	if err != nil {
		return TodayList{}, false, err
	}
	base := todayCursor{Org: orgID, Workspace: workspaceID, User: a.UserID, Date: day.date}
	after, err := readTodayCursor(cursor, base)
	if err != nil {
		return TodayList{}, false, err
	}
	workspaces, ok, err := r.todayWorkspaces(ctx, a, orgID, workspaceID)
	if err != nil || !ok {
		return TodayList{}, false, err
	}
	t := todayRead{Reader: r, actor: a, orgID: orgID, workspaces: workspaces, history: h, base: base, after: after, limit: pageSize(limit),
		all: cursor == "", projects: map[string]todayProject{}, statuses: map[string][]Status{}}
	out := TodayList{Today: day.date, TimeZone: zone, UTCFallback: fallback, Items: []TodayItem{}}
	if err := t.fill(ctx, day, &out); err != nil {
		return TodayList{}, false, err
	}
	out.RolloverInMs = max(day.end.Sub(now()).Milliseconds(), 1)
	return out, true, nil
}

// todayWorkspaces is the org's workspaces the actor can see, or the one asked
// for; false when that one is not among them.
func (r *Reader) todayWorkspaces(ctx context.Context, a access.Actor, orgID, workspaceID string) ([]TodayWorkspace, bool, error) {
	all, err := r.store.Workspaces(ctx, orgID)
	if err != nil {
		return nil, false, err
	}
	var visible []TodayWorkspace
	for _, w := range all {
		if (workspaceID == "" || w.ID == workspaceID) && access.Visible(a, access.Target{Kind: "workspace", ID: w.ID, OrgID: orgID}) {
			visible = append(visible, w)
		}
	}
	return visible, workspaceID == "" || len(visible) > 0, nil
}
