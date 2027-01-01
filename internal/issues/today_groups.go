package issues

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

// TodayGroupSize is the most items a page of a group of Today holds, the due
// list excepted: Today shows them in short, and refreshes often.
const TodayGroupSize = 50

type todayProject struct {
	workspace TodayWorkspace
	project   Project
}

// todayRead is one read of Today.
type todayRead struct {
	*Reader
	actor       access.Actor
	orgID       string
	workspaces  []TodayWorkspace
	history     TodayHistory
	base, after todayCursor
	limit       int
	all         bool // no cursor: the first page of every group

	projects map[string]todayProject // those the actor can read, by id
	statuses map[string][]Status     // by project id, read when a row needs them
}

// wants reports whether the group is on this page.
func (t *todayRead) wants(group string) bool { return t.all || t.after.Group == group }

func (t *todayRead) fill(ctx context.Context, day localDay, out *TodayList) error {
	ids, err := t.readProjects(ctx)
	if err != nil {
		return err
	}
	if out.DoneToday, out.LastDone, err = t.store.DoneToday(ctx, t.orgID, ids, t.actor.UserID, day.start, day.end); err != nil {
		return err
	}
	found, err := t.store.TodayIssues(ctx, t.orgID, ids, t.actor.UserID, day.date)
	if err != nil {
		return err
	}
	groups := t.sortOut(found, day.date)
	out.DueCount = len(groups[todayDue])
	if t.wants(todayDue) {
		page, places, more := pageOf(groups[todayDue], t.base, t.after, t.limit)
		if out.Items, out.places, err = t.issueRows(ctx, page, places); err != nil {
			return err
		}
		if more {
			out.NextCursor = places.after(len(page))
		}
	}
	if t.wants(todayNeeds) {
		if err := t.statusTimes(ctx, groups[todayNeeds]); err != nil {
			return err
		}
		if out.NeedsYou, err = t.issueGroup(ctx, todayNeeds, groups[todayNeeds]); err != nil {
			return err
		}
	}
	if t.wants(todayAgents) {
		if out.AgentsAtWork, err = t.issueGroup(ctx, todayAgents, groups[todayAgents]); err != nil {
			return err
		}
	}
	if t.wants(todayChanged) {
		out.Changed, err = t.changes(ctx, groups)
	}
	return err
}

// readProjects lists the projects of the workspaces that the actor can read.
func (t *todayRead) readProjects(ctx context.Context) ([]string, error) {
	ids := []string{}
	for _, w := range t.workspaces {
		for next := ""; ; {
			page, ok, err := t.Projects(ctx, t.actor, t.orgID, w.ID, next, MaxPageSize)
			if err != nil {
				return nil, err
			}
			if !ok {
				break
			}
			for _, p := range page.Projects {
				t.projects[p.ID] = todayProject{workspace: w, project: p}
				ids = append(ids, p.ID)
			}
			if next = page.NextCursor; next == "" {
				break
			}
		}
	}
	return ids, nil
}

// sortOut puts each issue in the first group it belongs to.
func (t *todayRead) sortOut(found []TodayIssue, date string) map[string][]todayRef {
	groups := map[string][]todayRef{}
	for _, i := range found {
		ref := todayRef{id: i.ID, projectID: i.ProjectID}
		group := ""
		switch {
		case i.AssigneeID == t.actor.UserID && i.DueDate != "" && i.DueDate <= date:
			group, ref.due = todayDue, i.DueDate
		case i.Waits && t.waitsForActor(i):
			group, ref.at = todayNeeds, i.StatusSince
		case i.ClaimedAt != nil:
			group, ref.at = todayAgents, *i.ClaimedAt
		default:
			continue // It waits for someone else.
		}
		groups[group] = append(groups[group], ref)
	}
	return groups
}

// waitsForActor reports whether the actor is the person a waiting issue waits
// for: its assignee or, without one, anyone who can edit the project.
func (t *todayRead) waitsForActor(i TodayIssue) bool {
	if i.AssigneeID != "" {
		return i.AssigneeID == t.actor.UserID
	}
	return access.Can(t.actor, access.Action{Name: CmdSetStatus, MinRole: access.RoleEditor},
		access.Target{Kind: KindProject, ID: i.ProjectID, OrgID: t.orgID})
}

// statusTimes sets when each issue came into its status, which its row knows
// only for a change of category.
func (t *todayRead) statusTimes(ctx context.Context, refs []todayRef) error {
	if t.history.StatusSince == nil {
		return nil
	}
	byProject := map[string][]string{}
	for _, r := range refs {
		byProject[r.projectID] = append(byProject[r.projectID], r.id)
	}
	for project, ids := range byProject {
		since, err := t.history.StatusSince(ctx, project, ids)
		if err != nil {
			return err
		}
		for k := range refs {
			if at, ok := since[refs[k].id]; ok && at.After(refs[k].at) {
				refs[k].at = at
			}
		}
	}
	return nil
}

func (t *todayRead) issueGroup(ctx context.Context, group string, refs []todayRef) (*TodayIssues, error) {
	base := t.base
	base.Group = group
	page, places, more := pageOf(refs, base, t.after, min(t.limit, TodayGroupSize))
	rows, places, err := t.issueRows(ctx, page, places)
	if err != nil {
		return nil, err
	}
	out := &TodayIssues{Count: len(refs), Items: rows, places: places}
	if more {
		out.NextCursor = places.after(len(rows))
	}
	return out, nil
}

// issueRows reads the rows of a page. An issue that went away since the page
// was cut is left out, with its place.
func (t *todayRead) issueRows(ctx context.Context, page []todayRef, places todayPlaces) ([]TodayItem, todayPlaces, error) {
	rows, err := t.itemsByID(ctx, page)
	if err != nil {
		return nil, nil, err
	}
	out, kept := []TodayItem{}, places[:1:1]
	for k, ref := range page {
		item, ok := rows[ref.id]
		if !ok {
			// The next page still starts after it.
			kept[len(kept)-1] = places[k+1]
			continue
		}
		if places[0].Group == todayNeeds {
			item.Since = &page[k].at
		}
		out, kept = append(out, item), append(kept, places[k+1])
	}
	return out, kept, nil
}

func (t *todayRead) itemsByID(ctx context.Context, page []todayRef) (map[string]TodayItem, error) {
	var ids []string
	for _, r := range page {
		if r.change == nil || r.change.ItemKind == KindIssue {
			ids = append(ids, r.id)
		}
	}
	out := map[string]TodayItem{}
	if len(ids) == 0 {
		return out, nil
	}
	is, err := t.store.IssuesByID(ctx, t.orgID, ids)
	if err != nil {
		return nil, err
	}
	for _, i := range is {
		p, ok := t.projects[i.ProjectID]
		if !ok {
			continue // A project the actor can't read, or made since.
		}
		statuses, err := t.statusesOf(ctx, i.ProjectID)
		if err != nil {
			return nil, err
		}
		out[i.ID] = TodayItem{Workspace: p.workspace, Project: p.project, Statuses: statuses, Issue: i}
	}
	return out, nil
}

func (t *todayRead) statusesOf(ctx context.Context, projectID string) ([]Status, error) {
	if s, ok := t.statuses[projectID]; ok {
		return s, nil
	}
	s, err := t.store.Statuses(ctx, t.orgID, projectID)
	if err != nil {
		return nil, err
	}
	t.statuses[projectID] = s
	return s, nil
}

// changes is the last group: what changed in each workspace since the actor
// last looked at it, without the issues that another group has.
func (t *todayRead) changes(ctx context.Context, groups map[string][]todayRef) (*TodayChanges, error) {
	visits, err := t.store.TodayVisits(ctx, t.orgID, t.actor.UserID)
	if err != nil {
		return nil, err
	}
	shown := map[string]bool{}
	for _, refs := range groups {
		for _, r := range refs {
			shown[r.id] = true
		}
	}
	first := now().Add(-TodayFirstLook)
	out := &TodayChanges{Items: []TodayChange{}}
	var refs []todayRef
	for _, w := range t.workspaces {
		since := first
		if v, ok := visits[w.ID]; ok {
			since = v.Since
		}
		if out.Since.IsZero() || since.Before(out.Since) {
			out.Since = since
		}
		found, partial, err := t.changedIn(ctx, w, since)
		if err != nil {
			return nil, err
		}
		out.Partial = out.Partial || partial
		for _, c := range found {
			if !shown[c.ItemID] {
				refs = append(refs, todayRef{id: c.ItemID, at: c.Last.At, change: &c})
			}
		}
	}
	if out.Since.IsZero() {
		out.Since = first
	}
	out.Count = len(refs)
	return out, t.changeRows(ctx, refs, out)
}

func (t *todayRead) changedIn(ctx context.Context, w TodayWorkspace, since time.Time) ([]TodayChange, bool, error) {
	if t.history.Changed == nil {
		return nil, false, nil
	}
	found, partial, err := t.history.Changed(ctx, w.ID, since)
	for k := range found {
		found[k].Workspace = w
	}
	return found, partial, err
}

// changeRows fills the page of the changes.
func (t *todayRead) changeRows(ctx context.Context, refs []todayRef, out *TodayChanges) error {
	base := t.base
	base.Group = todayChanged
	page, places, more := pageOf(refs, base, t.after, min(t.limit, TodayGroupSize))
	rows, err := t.itemsByID(ctx, page)
	if err != nil {
		return err
	}
	out.places = places[:1:1]
	for k, ref := range page {
		c := *ref.change
		if c.ItemKind == KindIssue {
			item, ok := rows[ref.id]
			if !ok {
				out.places[len(out.places)-1] = places[k+1]
				continue
			}
			c.Issue = &item
		}
		out.Items, out.places = append(out.Items, c), append(out.places, places[k+1])
	}
	if more {
		out.NextCursor = out.places.after(len(out.Items))
	}
	return nil
}
