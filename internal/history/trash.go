package history

import (
	"context"
	"slices"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// CmdTrashItem moves a page, folder, issue, project or workspace and its
// descendants to the trash (AD-28).
const CmdTrashItem = "history.TrashItem"

func init() {
	// AD-4 admin_or_owner: the pipeline checks Editor. The kind's stamp then
	// checks who created the item and what goes with it; a project or a
	// workspace needs an Admin (checked here).
	pipeline.Register(CmdTrashItem, access.RoleEditor, trashItem)
}

// TrashItem creates one trash unit and stamps the item and every live
// descendant with it, in one transaction. The trashed item disappears from
// every list; a direct read returns `trashed`. A page or issue gets a
// version of its state before the trash, labelled with the actor.
type TrashItem struct {
	OrgID    string `json:"orgId"`
	ItemKind string `json:"itemKind"`
	ItemID   string `json:"itemId"`
	// SubIssues is required when an issue has sub-issues: "trash" or
	// "detach" (AD-28).
	SubIssues string `json:"subIssues,omitempty"`

	unitID   string
	affected []pipeline.ItemRef
	before   *pipeline.Snapshot
	// detached are the sub-issues a "detach" trash cleared, with their state before.
	detached map[pipeline.ItemRef]pipeline.Snapshot
	// cleared is the parent each of them lost, for its activity.
	cleared map[pipeline.ItemRef]pipeline.FieldChange
}

func (c *TrashItem) Action() string         { return CmdTrashItem }
func (c *TrashItem) File() pipeline.FileRef { return pipeline.OrgFile(c.OrgID) }
func (c *TrashItem) Target() access.Target {
	return access.Target{Kind: c.ItemKind, ID: c.ItemID, OrgID: c.OrgID}
}
func (c *TrashItem) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return c.affected, nil }
func (c *TrashItem) MutatesItem() bool                               { return true }
func (c *TrashItem) History() pipeline.HistoryPolicy                 { return pipeline.HistoryNone }
func (c *TrashItem) Inverse() *pipeline.Inverse                      { return nil }
func (c *TrashItem) Audit() string                                   { return trashAudit(c.ItemKind) }
func (c *TrashItem) AuditDetails() map[string]any {
	return map[string]any{"itemKind": c.ItemKind, "itemId": c.ItemID, "trashUnitId": c.unitID}
}

// Trashed is history.TrashItem's result.
type Trashed struct {
	TrashUnitID string             `json:"trashUnitId"`
	Items       []pipeline.ItemRef `json:"items"`
	// Detached are the sub-issues a "detach" trash left without a parent.
	Detached []pipeline.ItemRef `json:"detached,omitempty"`
}

func (c *TrashItem) root() pipeline.ItemRef { return pipeline.ItemRef{Kind: c.ItemKind, ID: c.ItemID} }

// capture reads the root's state before the trash (the versions hook's
// PreWrite step).
func (c *TrashItem) capture(ctx context.Context, tx pipeline.Tx) error {
	vk, ok := pipeline.Versioned(c.ItemKind)
	if !ok || !shared.IsUUIDv7(c.ItemID) {
		return nil
	}
	snap, found, err := vk.Snapshot(ctx, tx, c.ItemID)
	if err != nil || !found {
		return err
	}
	c.before = &snap
	return nil
}

// record stores the root's pre-trash state as a version by the actor: an
// agent's trash is an agent version, a user's a saved one.
func (c *TrashItem) record(ctx context.Context, p Port, a access.Actor, item pipeline.ItemRef) (Version, error) {
	kind := KindSave
	if agent(a) {
		kind = KindAgent
	}
	// A detached sub-issue keeps its state from before its parent was cleared.
	if snap, ok := c.detached[item]; ok {
		return insert(ctx, p, a, item, kind, a.UserID, a.Label(), snap)
	}
	if item != c.root() || c.before == nil {
		return Version{}, nil
	}
	return insert(ctx, p, a, item, kind, a.UserID, a.Label(), *c.before)
}

func trashItem(ctx context.Context, tx pipeline.Tx, a access.Actor, c *TrashItem) (any, error) {
	if c.ItemKind != ItemPage && c.ItemKind != ItemFolder && c.ItemKind != ItemIssue && !container(c.ItemKind) {
		return nil, shared.Invalid("itemKind", "itemKind must be page, folder, issue, project or workspace")
	}
	if container(c.ItemKind) && access.RoleOn(a, c.Target()) < access.RoleAdmin {
		return nil, pipeline.Errorf(pipeline.CodeForbidden, "%s not allowed on %s", CmdTrashItem, c.ItemKind)
	}
	if container(c.ItemKind) && agent(a) {
		return nil, pipeline.Errorf(pipeline.CodeForbidden, "%s of a %s is only for signed-in users", CmdTrashItem, c.ItemKind)
	}
	if err := shared.CheckID("itemId", c.ItemID); err != nil {
		return nil, err
	}
	switch c.SubIssues {
	case "", "trash", "detach":
	default:
		return nil, shared.Invalid("subIssues", "subIssues must be trash or detach")
	}
	if c.SubIssues != "" && c.ItemKind != ItemIssue {
		return nil, shared.Invalid("subIssues", "subIssues applies only to an issue")
	}
	t, ok := pipeline.TrashableKind(c.ItemKind)
	if !ok {
		return nil, shared.Invalid("itemKind", "%s cannot be trashed", c.ItemKind)
	}
	c.unitID = uuid.NewV7().String()
	res, err := t.Stamp(ctx, tx, pipeline.TrashRequest{ID: c.ItemID, UnitID: c.unitID, Actor: a, SubIssues: c.SubIssues})
	if err != nil {
		return nil, err
	}
	if err := activityPort(tx).InsertTrashUnit(ctx, TrashUnit{
		ID: c.unitID, RootKind: c.ItemKind, RootID: c.ItemID, OriginalParentID: res.ParentID,
		TrashedBy: a.UserID, ActorLabel: a.Label(), Client: a.Client, CreatedAt: now(),
	}); err != nil {
		return nil, err
	}
	// Detached sub-issues changed too: they are affected, not trashed.
	c.affected = append(slices.Clone(res.Items), res.Changed...)
	for i, it := range res.Changed {
		if i < len(res.ChangedBefore) {
			if c.detached == nil {
				c.detached = map[pipeline.ItemRef]pipeline.Snapshot{}
				c.cleared = map[pipeline.ItemRef]pipeline.FieldChange{}
			}
			c.detached[it] = res.ChangedBefore[i]
			c.cleared[it] = res.ChangedValues[i]
		}
	}
	return Trashed{TrashUnitID: c.unitID, Items: res.Items, Detached: res.Changed}, nil
}
