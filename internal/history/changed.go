package history

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// changesRead is how many of the newest changes ChangedItems reads: more than
// anyone looks through, and few enough to answer at once.
const changesRead = 2000

// Change is one activity row, as far as ChangedItems needs it. Item is what
// the row is about, and Affected every item its command changed.
type Change struct {
	ItemEvent
	CommandID string
	Item      pipeline.ItemRef
	Affected  []pipeline.ItemRef
}

// LiveItem is an item that is not trashed, nor in a trashed container
// or a knowledge base that is off. Container is the project or knowledge base
// that decides who may read it.
type LiveItem struct {
	Name        string
	Container   pipeline.ItemRef
	WorkspaceID string
}

// ChangedItem is a page or issue that others changed.
type ChangedItem struct {
	Item pipeline.ItemRef
	Name string
	// Changes counts the commands, or bursts of autosaves, that changed it.
	Changes int
	// Last is the newest of them. Of its values it has only how many criteria
	// were ticked, which no permission hides.
	Last ItemEvent
}

// ChangedItems lists the workspace's pages and issues that anyone but the
// actor changed after since, in no order: the ones the actor can read and
// that are live. The actor's own changes are those they made in person: an
// agent that acts for them is someone else here. partial says that there were
// more changes than are read.
func (r *Reader) ChangedItems(ctx context.Context, a access.Actor, orgID, workspaceID string, since time.Time) (items []ChangedItem, partial bool, err error) {
	if a.IsAnonymous() || !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(workspaceID) {
		return nil, false, nil
	}
	rows, err := r.store.ChangesSince(ctx, orgID, workspaceID, since, a.UserID, changesRead+1)
	if err != nil {
		return nil, false, err
	}
	if partial = len(rows) > changesRead; partial {
		rows = rows[:changesRead]
	}
	refs, changes := changesByItem(rows)
	if len(refs) == 0 {
		return nil, partial, nil
	}
	live, err := r.store.LiveItems(ctx, orgID, refs)
	if err != nil {
		return nil, false, err
	}
	m := &accessMemo{read: map[string]bool{}}
	for _, ref := range refs {
		it, ok := live[ref]
		// A link can touch an item of another workspace: that one lists it.
		if !ok || it.WorkspaceID != workspaceID || !m.canRead(a, orgID, it.Container.Kind, it.Container.ID) {
			continue
		}
		c := changes[ref]
		last := c.last.ItemEvent
		last.Changes = onlyCriteria(last.Changes)
		items = append(items, ChangedItem{Item: ref, Name: it.Name, Changes: c.count, Last: last})
	}
	return items, partial, nil
}

// onlyCriteria is the change of the ticked criteria alone, nil without one.
func onlyCriteria(changes []pipeline.FieldChange) []pipeline.FieldChange {
	for _, c := range changes {
		if c.Field == "criteria" {
			return []pipeline.FieldChange{c}
		}
	}
	return nil
}

type itemChanges struct {
	count   int
	last    Change
	command string // the last one counted
}

// changesByItem groups rows, newest first, by each page and issue they
// changed. A command that wrote a row for each of its items (eachIssue)
// counts once per item, and is told by the item's own row.
func changesByItem(rows []Change) ([]pipeline.ItemRef, map[pipeline.ItemRef]*itemChanges) {
	var refs []pipeline.ItemRef
	byItem := map[pipeline.ItemRef]*itemChanges{}
	for _, row := range rows {
		touched := row.Affected
		if !contains(touched, row.Item) {
			touched = append(touched, row.Item)
		}
		for _, ref := range touched {
			if ref.Kind != ItemPage && ref.Kind != ItemIssue {
				continue
			}
			c := byItem[ref]
			if c == nil {
				c = &itemChanges{last: row}
				byItem[ref] = c
				refs = append(refs, ref)
			}
			if row.CommandID == c.last.CommandID && row.Item == ref {
				c.last = row
			}
			if row.CommandID != c.command {
				c.count++
				c.command = row.CommandID
			}
		}
	}
	return refs, byItem
}

// Viewer reads for one actor in one organization, for the adapters: they pass
// history's reads on to another module without knowing the actor.
type Viewer struct {
	r     *Reader
	actor access.Actor
	orgID string
}

// As binds the reader to the actor and the organization.
func (r *Reader) As(a access.Actor, orgID string) Viewer { return Viewer{r, a, orgID} }

// ChangedItems is Reader.ChangedItems for the viewer.
func (v Viewer) ChangedItems(ctx context.Context, workspaceID string, since time.Time) ([]ChangedItem, bool, error) {
	return v.r.ChangedItems(ctx, v.actor, v.orgID, workspaceID, since)
}

// StatusSince is Reader.StatusSince for the viewer.
func (v Viewer) StatusSince(ctx context.Context, projectID string, issueIDs []string) (map[string]time.Time, error) {
	return v.r.StatusSince(ctx, v.actor, v.orgID, projectID, issueIDs)
}

// StatusSince is when each of the project's issues last changed status, from
// its activity; an issue that never did is left out.
func (r *Reader) StatusSince(ctx context.Context, a access.Actor, orgID, projectID string, issueIDs []string) (map[string]time.Time, error) {
	if !shared.IsUUIDv7(orgID) || !access.CanRead(a, access.Target{Kind: ItemProject, ID: projectID, OrgID: orgID}) {
		return nil, nil
	}
	return r.store.StatusSince(ctx, orgID, projectID, issueIDs)
}

// IntoStatus is the change that put an issue in its status: who made it, and
// when. It is the issue's creation when its status never changed, and nil
// when the actor can't read the project or the activity doesn't say.
func (v Viewer) IntoStatus(ctx context.Context, projectID, issueID string) (*Change, error) {
	if !shared.IsUUIDv7(v.orgID) || !access.CanRead(v.actor, access.Target{Kind: ItemProject, ID: projectID, OrgID: v.orgID}) {
		return nil, nil
	}
	return v.r.store.IntoStatus(ctx, v.orgID, projectID, issueID)
}
