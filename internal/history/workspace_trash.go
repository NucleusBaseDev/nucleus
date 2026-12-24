package history

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

const (
	CmdRestoreWorkspaceItem = "history.RestoreWorkspaceItem"
	CmdPurgeWorkspaceItem   = "history.PurgeWorkspaceItem"
	AuditItemPurged         = "item_purged"
)

func init() {
	pipeline.Register(CmdRestoreWorkspaceItem, access.RoleEditor, restoreWorkspaceItem)
	pipeline.Register(CmdPurgeWorkspaceItem, access.RoleAdmin, purgeWorkspaceItem)
}

// TrashedItem describes one independently restorable unit, never every
// descendant. Location is the current destination if this unit is restored.
type TrashedItem struct {
	UnitID        string    `json:"trashUnitId"`
	ItemKind      string    `json:"itemKind"`
	ItemID        string    `json:"itemId"`
	Name          string    `json:"name"`
	Location      string    `json:"location"`
	ParentTrashed bool      `json:"parentTrashed"`
	TrashedBy     string    `json:"-"`
	ActorLabel    string    `json:"actorLabel"`
	TrashedAt     time.Time `json:"trashedAt"`
	CanPurge      bool      `json:"canPurge"`
}

type WorkspaceTrashPort interface {
	WorkspaceTrashUnit(ctx context.Context, workspaceID, unitID string) (TrashedItem, bool, error)
	RestoreUnit(ctx context.Context, unitID string) ([]pipeline.ItemRef, error)
	PurgeUnit(ctx context.Context, unitID string) error
}

func workspaceAdmin(a access.Actor, orgID, wsID string) bool {
	return access.RoleOn(a, access.Target{Kind: ItemWorkspace, OrgID: orgID, ID: wsID}) >= access.RoleAdmin
}

func (t TrashedItem) ownEditable(a access.Actor, orgID string) bool {
	return t.TrashedBy == a.UserID && access.RoleOn(a, access.Target{Kind: t.ItemKind, ID: t.ItemID, OrgID: orgID}) >= access.RoleEditor
}

// WorkspaceTrash shows workspace administrators every unit. Other editors
// can recover their own deletions while they still have access to the item.
// An agent sees what it may restore: its user's own deletions, whatever the
// user's role.
func (r *Reader) WorkspaceTrash(ctx context.Context, a access.Actor, orgID, wsID string) ([]TrashedItem, error) {
	rows, err := r.trashedItems(ctx, a, orgID, wsID, "")
	if err != nil {
		return nil, err
	}
	admin := workspaceAdmin(a, orgID, wsID)
	out := []TrashedItem{}
	for _, t := range rows {
		if (admin && !agent(a)) || t.ownEditable(a, orgID) {
			t.CanPurge = admin && a.Kind == access.KindUser
			out = append(out, t)
		}
	}
	return out, nil
}

// TrashedItem finds one unit that the actor's user can see in the workspace
// trash. Any other unit is `not_found`, so its existence isn't revealed.
// Seeing a unit doesn't allow an agent to restore it: the command decides.
func (r *Reader) TrashedItem(ctx context.Context, a access.Actor, orgID, wsID, unitID string) (TrashedItem, error) {
	if !shared.IsUUIDv7(unitID) {
		return TrashedItem{}, shared.Invalid("trashUnitId", "trashUnitId must be a lowercase UUIDv7")
	}
	rows, err := r.trashedItems(ctx, a, orgID, wsID, unitID)
	if err != nil {
		return TrashedItem{}, err
	}
	if len(rows) != 1 || (!workspaceAdmin(a, orgID, wsID) && !rows[0].ownEditable(a, orgID)) {
		return TrashedItem{}, pipeline.Errorf(pipeline.CodeNotFound, "trash item not found")
	}
	return rows[0], nil
}

// trashedItems reads the units of a workspace the actor can see, before any
// check of the units themselves.
func (r *Reader) trashedItems(ctx context.Context, a access.Actor, orgID, wsID, unitID string) ([]TrashedItem, error) {
	target := access.Target{Kind: ItemWorkspace, ID: wsID, OrgID: orgID}
	if !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(wsID) || !access.Visible(a, target) {
		return nil, pipeline.Errorf(pipeline.CodeNotFound, "workspace not found")
	}
	live, err := r.store.WorkspaceLive(ctx, orgID, wsID)
	if err != nil {
		return nil, err
	}
	if !live {
		return nil, pipeline.Errorf(pipeline.CodeNotFound, "workspace not found")
	}
	return r.store.WorkspaceTrash(ctx, orgID, wsID, unitID)
}

// The unit id binds the command to the deletion the user saw. After a
// restore and a second trash, the previous confirmation no longer applies.
type workspaceItemCmd struct {
	containerCmd
	WorkspaceID string `json:"workspaceId"`
	UnitID      string `json:"trashUnitId"`
}

// unit finds the unit and checks who may act on it: a workspace admin, or
// for a restore the user who trashed it while they can still edit it. An
// agent restores only its user's own deletions, an Admin's agent too.
func (c *workspaceItemCmd) unit(ctx context.Context, p WorkspaceTrashPort, a access.Actor, purge bool) (TrashedItem, error) {
	if !shared.IsUUIDv7(c.WorkspaceID) || !shared.IsUUIDv7(c.ItemID) || !shared.IsUUIDv7(c.UnitID) {
		return TrashedItem{}, shared.Invalid("itemId", "workspaceId, itemId and trashUnitId must be lowercase UUIDv7s")
	}
	t, ok, err := p.WorkspaceTrashUnit(ctx, c.WorkspaceID, c.UnitID)
	if err != nil {
		return TrashedItem{}, err
	}
	if !ok || t.ItemKind != c.ItemKind || t.ItemID != c.ItemID {
		return TrashedItem{}, pipeline.Errorf(pipeline.CodeNotFound, "trash item not found")
	}
	if agent(a) && !t.ownEditable(a, c.OrgID) {
		return TrashedItem{}, pipeline.Errorf(pipeline.CodeForbidden, "an agent may restore only what its user moved to the trash and can still edit").
			WithDetails(map[string]any{"reason": "trashed_by"})
	}
	if !workspaceAdmin(a, c.OrgID, c.WorkspaceID) && (purge || !t.ownEditable(a, c.OrgID)) {
		return TrashedItem{}, pipeline.Errorf(pipeline.CodeForbidden, "cannot manage this trash item")
	}
	return t, nil
}

type RestoreWorkspaceItem struct{ workspaceItemCmd }

func (*RestoreWorkspaceItem) Action() string { return CmdRestoreWorkspaceItem }
func (*RestoreWorkspaceItem) Audit() string  { return "" }

func restoreWorkspaceItem(ctx context.Context, tx pipeline.Tx, a access.Actor, c *RestoreWorkspaceItem) (any, error) {
	p := tx.Port(PortHistory).(WorkspaceTrashPort)
	t, err := c.unit(ctx, p, a, false)
	if err != nil {
		return nil, err
	}
	if t.ParentTrashed {
		return nil, shared.Conflict("parent_trashed", "restore the parent first")
	}
	c.affected, err = p.RestoreUnit(ctx, t.UnitID)
	if err != nil {
		return nil, err
	}
	return t, nil
}

type PurgeWorkspaceItem struct{ workspaceItemCmd }

func (*PurgeWorkspaceItem) Action() string { return CmdPurgeWorkspaceItem }
func (*PurgeWorkspaceItem) Audit() string  { return AuditItemPurged }

// UserOnly: no agent deletes permanently, whatever its user's role (AD-14).
func (*PurgeWorkspaceItem) UserOnly() {}

func purgeWorkspaceItem(ctx context.Context, tx pipeline.Tx, a access.Actor, c *PurgeWorkspaceItem) (any, error) {
	p := tx.Port(PortHistory).(WorkspaceTrashPort)
	t, err := c.unit(ctx, p, a, true)
	if err != nil {
		return nil, err
	}
	c.name = t.Name
	if err := p.PurgeUnit(ctx, t.UnitID); err != nil {
		return nil, err
	}
	// Only the workspace survives to announce the change to its trash.
	c.affected = []pipeline.ItemRef{{Kind: ItemWorkspace, ID: c.WorkspaceID}}
	return RestoredItem{ItemKind: t.ItemKind, ItemID: t.ItemID, Name: t.Name}, nil
}
