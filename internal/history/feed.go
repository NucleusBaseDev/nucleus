package history

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// ActivityFilter narrows a workspace's activity (FR-70). Empty fields do
// not filter. FolderID matches the folder and everything inside it.
type ActivityFilter struct {
	ActorID string
	// ActorKind is "user" or "agent": what people did themselves, or what agents did for them.
	ActorKind string
	Client    string
	Action    string
	ItemKind  string
	ProjectID string
	FolderID  string
	Since     time.Time
	Until     time.Time
}

// ActivityCursor is the position after the last entry returned.
type ActivityCursor struct {
	UpdatedAt time.Time `json:"u"`
	ID        string    `json:"i"`
}

// StoredEntry is an activity row as read, with what the store knows of its
// item and version now.
type StoredEntry struct {
	Entry
	// ItemKey is an issue's PREFIX-N key.
	ItemKey string
	// ItemLive: the item exists and is not trashed.
	ItemLive bool
	// RevertVersionID is the item's version just before VersionID: the
	// state the command changed, which Revert restores.
	RevertVersionID string
	// VersionExpired: VersionID or its predecessor was pruned.
	VersionExpired bool
}

// ActivityEntry is one entry of the feed (API and MCP).
type ActivityEntry struct {
	ID            string   `json:"id"`
	CommandID     string   `json:"commandId"`
	Command       string   `json:"command"`
	Action        string   `json:"action"`
	ActorID       string   `json:"actorId"`
	ActorLabel    string   `json:"actorLabel"`
	ActorKind     string   `json:"actorKind"`
	Client        string   `json:"client,omitempty"`
	ItemKind      string   `json:"itemKind"`
	ItemID        string   `json:"itemId"`
	ItemName      string   `json:"itemName"`
	ItemKey       string   `json:"itemKey,omitempty"`
	ItemLive      bool     `json:"itemLive"`
	ProjectID     string   `json:"projectId,omitempty"`
	FolderID      string   `json:"folderId,omitempty"`
	ChangedFields []string `json:"changedFields"`
	// Changes are the old and new values of the changed fields. An entry whose
	// command records none has none, and neither has one from before values
	// were recorded.
	Changes        []pipeline.FieldChange `json:"changes,omitempty"`
	VersionID      string                 `json:"versionId,omitempty"`
	VersionExpired bool                   `json:"versionExpired,omitempty"`
	CanRevert      bool                   `json:"canRevert"`
	// RevertVersionID is the version Revert restores (the state before this entry), when CanRevert.
	RevertVersionID string             `json:"revertVersionId,omitempty"`
	Affected        []pipeline.ItemRef `json:"affected"`
	CreatedAt       time.Time          `json:"createdAt"`
	UpdatedAt       time.Time          `json:"updatedAt"`
}

// ActivityList is one page of the feed, newest first.
type ActivityList struct {
	Entries    []ActivityEntry `json:"entries"`
	NextCursor string          `json:"nextCursor,omitempty"`
}

// Page size of the feed.
const (
	DefaultActivityLimit = 50
	MaxActivityLimit     = 100
	// activityScan caps the rows read for one page, so a viewer who can
	// see little of a busy workspace still gets an answer.
	activityScan = 2000
)

func badCursor() error {
	return pipeline.Errorf(pipeline.CodeValidation, "cursor is not one this list returned").
		WithDetails(map[string]any{"reason": "cursor"})
}

func encodeActivityCursor(c ActivityCursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeActivityCursor(s string) (*ActivityCursor, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, badCursor()
	}
	var c ActivityCursor
	if json.Unmarshal(b, &c) != nil || !shared.IsUUIDv7(c.ID) || c.UpdatedAt.IsZero() {
		return nil, badCursor()
	}
	return &c, nil
}

func (f ActivityFilter) check() error {
	switch f.Action {
	case "", ActionCreate, ActionUpdate, ActionTrash:
	default:
		return shared.Invalid("action", "action must be create, update or trash")
	}
	switch access.ActorKind(f.ActorKind) {
	case "", access.KindUser, access.KindAgent:
	default:
		return shared.Invalid("actorKind", "actorKind must be user or agent")
	}
	if f.ItemKind != "" && !hasActivity(f.ItemKind) {
		return shared.Invalid("itemKind", "itemKind must be page, folder, issue or project")
	}
	for name, id := range map[string]string{"actorId": f.ActorID, "projectId": f.ProjectID, "folderId": f.FolderID} {
		if id == "" {
			continue
		}
		if err := shared.CheckID(name, id); err != nil {
			return err
		}
	}
	if !f.Since.IsZero() && !f.Until.IsZero() && f.Until.Before(f.Since) {
		return shared.Invalid("until", "until is before since")
	}
	return nil
}

// Activity lists the workspace's activity the actor may see: each entry is
// checked against the viewer's current access to its item, so losing
// access hides the item's history too.
func (r *Reader) Activity(ctx context.Context, a access.Actor, orgID, workspaceID string, f ActivityFilter, cursor string, limit int) (ActivityList, bool, error) {
	if a.IsAnonymous() || !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(workspaceID) ||
		!access.Visible(a, access.Target{Kind: "workspace", ID: workspaceID, OrgID: orgID}) {
		return ActivityList{}, false, nil
	}
	if live, err := r.store.WorkspaceLive(ctx, orgID, workspaceID); err != nil || !live {
		return ActivityList{}, false, err
	}
	if err := f.check(); err != nil {
		return ActivityList{}, false, err
	}
	after, err := decodeActivityCursor(cursor)
	if err != nil {
		return ActivityList{}, false, err
	}
	if limit <= 0 {
		limit = DefaultActivityLimit
	}
	limit = min(limit, MaxActivityLimit)
	// Access is resolved once per item for this request: a feed often
	// repeats the same items, and each check reads the org file.
	m := &accessMemo{read: map[string]bool{}, revert: map[string]bool{}}
	out, err := r.scanActivity(ctx, a, orgID, workspaceID, f, after, limit, m)
	if err != nil {
		return ActivityList{}, false, err
	}
	changes := make([][]pipeline.FieldChange, len(out.Entries))
	for k := range out.Entries {
		changes[k] = out.Entries[k].Changes
	}
	if err := r.withhold(ctx, a, orgID, changes, m); err != nil {
		return ActivityList{}, false, err
	}
	return out, true, nil
}

// scanActivity reads rows after the position until the page holds limit
// entries the viewer can read.
func (r *Reader) scanActivity(ctx context.Context, a access.Actor, orgID, workspaceID string, f ActivityFilter,
	after *ActivityCursor, limit int, m *accessMemo) (ActivityList, error) {
	out := ActivityList{Entries: []ActivityEntry{}}
	scanned := 0
	for scanned < activityScan {
		batch := limit + 1
		rows, err := r.store.Activity(ctx, orgID, workspaceID, f, after, batch)
		if err != nil {
			return ActivityList{}, err
		}
		for _, e := range rows {
			scanned++
			pos := ActivityCursor{UpdatedAt: e.UpdatedAt, ID: e.ID}
			if !m.canRead(a, orgID, e.ItemKind, e.ItemID) {
				after = &pos
				continue
			}
			if len(out.Entries) == limit {
				// One more readable entry exists: the page ends before it.
				out.NextCursor = encodeActivityCursor(*after)
				return out, nil
			}
			out.Entries = append(out.Entries, r.entry(a, orgID, e, m))
			after = &pos
		}
		if len(rows) < batch {
			return out, nil
		}
	}
	if after != nil {
		out.NextCursor = encodeActivityCursor(*after)
	}
	return out, nil
}

// accessMemo caches one feed request's access answers per item.
type accessMemo struct{ read, revert map[string]bool }

func (m *accessMemo) canRead(a access.Actor, orgID, kind, id string) bool {
	ok, seen := m.read[kind+":"+id]
	if !seen {
		ok = access.CanRead(a, access.Target{Kind: kind, ID: id, OrgID: orgID})
		m.read[kind+":"+id] = ok
	}
	return ok
}

func (m *accessMemo) canRestore(a access.Actor, orgID, kind, id string) bool {
	ok, seen := m.revert[kind+":"+id]
	if !seen {
		ok = access.Can(a, access.Action{Name: CmdRestoreVersion, MinRole: access.RoleEditor}, access.Target{Kind: kind, ID: id, OrgID: orgID})
		m.revert[kind+":"+id] = ok
	}
	return ok
}

func (r *Reader) entry(a access.Actor, orgID string, e StoredEntry, m *accessMemo) ActivityEntry {
	expired := e.VersionID != "" && e.VersionExpired
	versioned := e.ItemKind == ItemPage || e.ItemKind == ItemIssue
	canRevert := versioned && e.RevertVersionID != "" && !expired && e.ItemLive && m.canRestore(a, orgID, e.ItemKind, e.ItemID)
	revertTo := ""
	if canRevert {
		revertTo = e.RevertVersionID
	}
	fields := e.ChangedFields
	if fields == nil {
		fields = []string{}
	}
	affected := e.Affected
	if affected == nil {
		affected = []pipeline.ItemRef{}
	}
	return ActivityEntry{
		ID: e.ID, CommandID: e.CommandID, Command: e.Command, Action: e.Action,
		ActorID: e.ActorID, ActorLabel: e.ActorLabel, ActorKind: e.ActorKind, Client: e.Client,
		ItemKind: e.ItemKind, ItemID: e.ItemID, ItemName: e.ItemName, ItemKey: e.ItemKey, ItemLive: e.ItemLive,
		ProjectID: e.ProjectID, FolderID: e.FolderID, ChangedFields: fields, Changes: e.Changes, VersionID: e.VersionID,
		VersionExpired: expired, CanRevert: canRevert, RevertVersionID: revertTo, Affected: affected,
		CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
}
