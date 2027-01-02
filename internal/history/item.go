package history

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// An item's own activity (BEN-46): the rows about one page or issue, read
// with the same access rule as the feed (the viewer must be able to read the
// item), for views that show an item's history in place, such as an issue's
// timeline. Ordered by creation (an event stays where it happened), keyset
// paged on (created_at, id).

// ItemPosition is a keyset position in an item's activity.
type ItemPosition struct {
	At time.Time
	ID string
}

// ItemEvent is one activity row about an item.
type ItemEvent struct {
	ID string
	// At is when the row was made, and UpdatedAt when it last changed: later for
	// a burst of autosaves.
	At            time.Time
	UpdatedAt     time.Time
	ActorID       string
	ActorLabel    string
	ActorKind     string
	Client        string
	Command       string
	Action        string
	ChangedFields []string
	// Changes are the old and new values; nil for a row without them.
	Changes []pipeline.FieldChange
}

// ItemActivity lists the item's activity after the position, oldest first
// (newest first when newest is set), at most limit, leaving out the rows of
// the commands named in exclude; false when the item is not readable or not
// live.
func (r *Reader) ItemActivity(ctx context.Context, a access.Actor, orgID, kind, itemID string, exclude []string,
	after *ItemPosition, newest bool, limit int) ([]ItemEvent, bool, error) {
	if a.IsAnonymous() || !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(itemID) || (kind != ItemPage && kind != ItemIssue) ||
		!access.CanRead(a, access.Target{Kind: kind, ID: itemID, OrgID: orgID}) {
		return nil, false, nil
	}
	if live, err := r.store.ItemLive(ctx, orgID, kind, itemID); err != nil || !live {
		return nil, false, err
	}
	if limit <= 0 {
		limit = DefaultActivityLimit
	}
	rows, err := r.store.ItemActivity(ctx, orgID, kind, itemID, exclude, after, newest, limit)
	if err != nil {
		return nil, false, err
	}
	for k := range rows {
		if rows[k].ChangedFields == nil {
			rows[k].ChangedFields = []string{}
		}
	}
	changes := make([][]pipeline.FieldChange, len(rows))
	for k := range rows {
		changes[k] = rows[k].Changes
	}
	if err := r.withhold(ctx, a, orgID, changes, &accessMemo{read: map[string]bool{}}); err != nil {
		return nil, false, err
	}
	return rows, true, nil
}

// ItemEventPage reads a page of an item's activity: ItemActivity bound to
// one viewer and item.
type ItemEventPage func(ctx context.Context, after *ItemPosition, newest bool, limit int) ([]ItemEvent, bool, error)

// ItemEvents binds ItemActivity to the viewer and the item.
func (r *Reader) ItemEvents(a access.Actor, orgID, kind, itemID string, exclude []string) ItemEventPage {
	return func(ctx context.Context, after *ItemPosition, newest bool, limit int) ([]ItemEvent, bool, error) {
		return r.ItemActivity(ctx, a, orgID, kind, itemID, exclude, after, newest, limit)
	}
}
