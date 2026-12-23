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
	at := now()
	date, err := calendarDate(at, zone)
	if err != nil {
		return TodayList{}, false, err
	}
	var after todayCursor
	if cursor != "" {
		b, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil || json.Unmarshal(b, &after) != nil || after.Org != orgID || after.Workspace != workspaceID || after.User != a.UserID || after.Date != date || !shared.IsUUIDv7(after.ID) || !ValidDate(after.Due) {
			return TodayList{}, false, badCursor()
		}
	}
	workspaces, err := r.store.Workspaces(ctx, orgID)
	if err != nil {
		return TodayList{}, false, err
	}
	if workspaceID != "" {
		found := false
		for _, w := range workspaces {
			if w.ID == workspaceID && access.Visible(a, access.Target{Kind: "workspace", ID: w.ID, OrgID: orgID}) {
				found = true
			}
		}
		if !found {
			return TodayList{}, false, nil
		}
	}
	items := []TodayItem{}
	doneToday := 0
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return TodayList{}, false, err
	}
	local := at.In(loc)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	end := start.AddDate(0, 0, 1)
	for _, w := range workspaces {
		if workspaceID != "" && w.ID != workspaceID || !access.Visible(a, access.Target{Kind: "workspace", ID: w.ID, OrgID: orgID}) {
			continue
		}
		for next := ""; ; {
			page, ok, err := r.Projects(ctx, a, orgID, w.ID, next, MaxPageSize)
			if err != nil {
				return TodayList{}, false, err
			}
			if !ok {
				break
			}
			for _, p := range page.Projects {
				count, err := r.store.DoneToday(ctx, orgID, p.ID, a.UserID, start, end)
				if err != nil {
					return TodayList{}, false, err
				}
				doneToday += count
				statuses, err := r.store.Statuses(ctx, orgID, p.ID)
				if err != nil {
					return TodayList{}, false, err
				}
				f := IssueFilter{AssigneeIDs: []string{a.UserID}, Due: []string{DueOverdue, DueToday}, Today: date, Sort: SortDue}
				for _, status := range statuses {
					if status.Category != CategoryDone {
						f.StatusIDs = append(f.StatusIDs, status.ID)
					}
				}
				if len(f.StatusIDs) == 0 {
					continue
				}
				for {
					is, keys, err := r.store.Issues(ctx, orgID, p.ID, f, MaxPageSize)
					if err != nil {
						return TodayList{}, false, err
					}
					for _, i := range is {
						if cursor == "" || i.DueDate > after.Due || i.DueDate == after.Due && i.ID > after.ID {
							items = append(items, TodayItem{Workspace: w, Project: p, Statuses: statuses, Issue: i})
						}
					}
					if len(is) < MaxPageSize {
						break
					}
					f.After, f.AfterKey = is[len(is)-1].Number, keys[len(keys)-1]
				}
			}
			if page.NextCursor == "" {
				break
			}
			next = page.NextCursor
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Issue.DueDate == items[j].Issue.DueDate {
			return items[i].Issue.ID < items[j].Issue.ID
		}
		return items[i].Issue.DueDate < items[j].Issue.DueDate
	})
	rollover := end.Sub(now()).Milliseconds()
	if rollover < 1 {
		rollover = 1
	}
	out := TodayList{Today: date, TimeZone: zone, UTCFallback: fallback, DoneToday: doneToday, RolloverInMs: rollover, Items: items, cursorBase: todayCursor{Org: orgID, Workspace: workspaceID, User: a.UserID, Date: date}}
	n := pageSize(limit)
	if len(items) > n {
		out.NextCursor = out.CursorAfter(n - 1)
		out.Items = items[:n]
	}
	return out, true, nil
}
