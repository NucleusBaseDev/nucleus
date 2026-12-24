package issues

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"sort"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

type TodayWorkspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type TodayItem struct {
	Workspace TodayWorkspace `json:"workspace"`
	Project   Project        `json:"project"`
	Statuses  []Status       `json:"statuses"`
	Issue     Issue          `json:"issue"`
}
type TodayList struct {
	Today        string      `json:"today"`
	TimeZone     string      `json:"timeZone"`
	UTCFallback  bool        `json:"utcFallback"`
	DoneToday    int         `json:"doneToday"`
	RolloverInMs int64       `json:"rolloverInMs"`
	Items        []TodayItem `json:"items"`
	NextCursor   string      `json:"nextCursor,omitempty"`
	cursorBase   todayCursor
}
type todayCursor struct{ Org, Workspace, User, Date, Due, ID string }

// CursorAfter resumes after item k when an adapter cuts a page to a byte budget.
func (l TodayList) CursorAfter(k int) string {
	if k < 0 || k >= len(l.Items) {
		return ""
	}
	c := l.cursorBase
	c.Due, c.ID = l.Items[k].Issue.DueDate, l.Items[k].Issue.ID
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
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

// before reports whether the issue comes after the cursor: every issue comes
// after the zero cursor, which starts the list.
func (c todayCursor) before(i Issue) bool {
	return c.ID == "" || i.DueDate > c.Due || i.DueDate == c.Due && i.ID > c.ID
}

// readTodayCursor reads a cursor of the list that page describes; "" is the
// zero cursor.
func readTodayCursor(cursor string, page todayCursor) (todayCursor, error) {
	if cursor == "" {
		return todayCursor{}, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return todayCursor{}, badCursor()
	}
	var after todayCursor
	if json.Unmarshal(b, &after) != nil || !shared.IsUUIDv7(after.ID) || !ValidDate(after.Due) {
		return todayCursor{}, badCursor()
	}
	page.Due, page.ID = after.Due, after.ID
	if after != page {
		return todayCursor{}, badCursor()
	}
	return after, nil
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

// Today returns only the actor's own open, due issues in accessible projects.
// A cursor binds the scope, identity and calendar date to the original page.
func (r *Reader) Today(ctx context.Context, a access.Actor, orgID, workspaceID, cursor string, limit int) (TodayList, bool, error) {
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
	out := TodayList{Today: day.date, TimeZone: zone, UTCFallback: fallback, Items: []TodayItem{}, cursorBase: base}
	for _, w := range workspaces {
		if err := r.addWorkspaceToday(ctx, a, orgID, w, day, after, &out); err != nil {
			return TodayList{}, false, err
		}
	}
	sort.Slice(out.Items, func(i, j int) bool {
		x, y := out.Items[i].Issue, out.Items[j].Issue
		if x.DueDate == y.DueDate {
			return x.ID < y.ID
		}
		return x.DueDate < y.DueDate
	})
	out.RolloverInMs = max(day.end.Sub(now()).Milliseconds(), 1)
	if n := pageSize(limit); len(out.Items) > n {
		out.NextCursor = out.CursorAfter(n - 1)
		out.Items = out.Items[:n]
	}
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

// addWorkspaceToday adds what the actor has due, and has done today, in the
// workspace's projects they can read.
func (r *Reader) addWorkspaceToday(ctx context.Context, a access.Actor, orgID string, w TodayWorkspace, day localDay, after todayCursor, out *TodayList) error {
	for next := ""; ; {
		page, ok, err := r.Projects(ctx, a, orgID, w.ID, next, MaxPageSize)
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		for _, p := range page.Projects {
			done, err := r.store.DoneToday(ctx, orgID, p.ID, a.UserID, day.start, day.end)
			if err != nil {
				return err
			}
			out.DoneToday += done
			statuses, err := r.store.Statuses(ctx, orgID, p.ID)
			if err != nil {
				return err
			}
			due, err := r.dueIssues(ctx, orgID, p.ID, a.UserID, statuses, day.date, after)
			if err != nil {
				return err
			}
			for _, i := range due {
				out.Items = append(out.Items, TodayItem{Workspace: w, Project: p, Statuses: statuses, Issue: i})
			}
		}
		if page.NextCursor == "" {
			return nil
		}
		next = page.NextCursor
	}
}

// dueIssues is the project's open issues assigned to the user and due by the
// date, without those the cursor's page already listed.
func (r *Reader) dueIssues(ctx context.Context, orgID, projectID, userID string, statuses []Status, date string, after todayCursor) ([]Issue, error) {
	f := IssueFilter{AssigneeIDs: []string{userID}, Due: []string{DueOverdue, DueToday}, Today: date, Sort: SortDue}
	for _, status := range statuses {
		if status.Category != CategoryDone {
			f.StatusIDs = append(f.StatusIDs, status.ID)
		}
	}
	if len(f.StatusIDs) == 0 {
		return nil, nil // Without a status the filter would match every one.
	}
	var due []Issue
	for {
		is, keys, err := r.store.Issues(ctx, orgID, projectID, f, MaxPageSize)
		if err != nil {
			return nil, err
		}
		for _, i := range is {
			if after.before(i) {
				due = append(due, i)
			}
		}
		if len(is) < MaxPageSize {
			return due, nil
		}
		f.After, f.AfterKey = is[len(is)-1].Number, keys[len(keys)-1]
	}
}
