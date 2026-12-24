package history

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Container trash (FR-20, FR-21, AD-28, BEN-39): a project goes to its
// workspace's trash and a workspace to its organization's, each as one
// unit, through history.TrashItem. Restore brings one back intact;
// permanent delete removes it and everything it held.

const (
	ItemWorkspace = "workspace"

	CmdRestoreItem = "history.RestoreItem"
	CmdPurgeItem   = "history.PurgeItem"

	AuditContainerTrashed  = "container_trashed"
	AuditContainerRestored = "container_restored"
	AuditContainerPurged   = "container_purged"
)

func init() {
	pipeline.Register(CmdRestoreItem, access.RoleAdmin, restoreItem)
	pipeline.Register(CmdPurgeItem, access.RoleAdmin, purgeItem)
}

// container reports whether kind is a project or a workspace.
func container(kind string) bool { return kind == ItemProject || kind == ItemWorkspace }

// TrashPort is the container part of the history port.
type TrashPort interface {
	// TrashedUnit is the trash unit whose root is the item; false when the
	// item is live or does not exist.
	TrashedUnit(ctx context.Context, kind, id string) (TrashUnit, bool, error)
	// ContainerName is a project's or workspace's name, trashed included.
	ContainerName(ctx context.Context, kind, id string) (string, bool, error)
	// WorkspaceLive reports whether the workspace exists and is not trashed.
	WorkspaceLive(ctx context.Context, id string) (bool, error)
	// LiveWorkspaceNamed reports whether a live workspace other than
	// exceptID has the name, case ignored.
	LiveWorkspaceNamed(ctx context.Context, name, exceptID string) (bool, error)
	// ClearTrashUnit takes every row out of the unit and deletes it.
	ClearTrashUnit(ctx context.Context, unitID string) error
	// PurgeContainer deletes the project or workspace and every row it
	// holds, trashed ones included. It returns the containers deleted (the
	// workspace's projects too), so grants on them can go.
	PurgeContainer(ctx context.Context, kind, id string) ([]pipeline.ItemRef, error)
}

func trashPort(tx pipeline.Tx) TrashPort { return tx.Port(PortHistory).(TrashPort) }

// containerCmd is a command about one trashed project or workspace. A
// trashed project resolves to its workspace, so its workspace's admins
// act on it; a trashed workspace resolves to nothing below the
// organization, so the organization's admins do (AD-4).
type containerCmd struct {
	OrgID    string `json:"orgId"`
	ItemKind string `json:"itemKind"`
	ItemID   string `json:"itemId"`

	name     string
	affected []pipeline.ItemRef
}

func (c *containerCmd) File() pipeline.FileRef { return pipeline.OrgFile(c.OrgID) }
func (c *containerCmd) Target() access.Target {
	return access.Target{Kind: c.ItemKind, ID: c.ItemID, OrgID: c.OrgID}
}
func (c *containerCmd) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return c.affected, nil }
func (c *containerCmd) MutatesItem() bool                               { return true }
func (c *containerCmd) History() pipeline.HistoryPolicy                 { return pipeline.HistoryNone }
func (c *containerCmd) Inverse() *pipeline.Inverse                      { return nil }
func (c *containerCmd) AuditDetails() map[string]any {
	return map[string]any{"itemKind": c.ItemKind, "itemId": c.ItemID, "name": c.name}
}

// unit validates the command and finds the item's trash unit.
func (c *containerCmd) unit(ctx context.Context, p TrashPort) (TrashUnit, error) {
	if !container(c.ItemKind) {
		return TrashUnit{}, shared.Invalid("itemKind", "itemKind must be project or workspace")
	}
	if !shared.IsUUIDv7(c.ItemID) {
		return TrashUnit{}, shared.Invalid("itemId", "itemId must be a lowercase UUIDv7")
	}
	name, ok, err := p.ContainerName(ctx, c.ItemKind, c.ItemID)
	if err != nil {
		return TrashUnit{}, err
	}
	if !ok {
		return TrashUnit{}, pipeline.Errorf(pipeline.CodeNotFound, "%s not found", c.ItemKind)
	}
	c.name = name
	u, ok, err := p.TrashedUnit(ctx, c.ItemKind, c.ItemID)
	if err != nil {
		return TrashUnit{}, err
	}
	if !ok {
		return TrashUnit{}, shared.Conflict("not_trashed", "the %s is not in the trash", c.ItemKind)
	}
	return u, nil
}

// RestoredItem is the result of a restore or a permanent delete.
type RestoredItem struct {
	ItemKind string `json:"itemKind"`
	ItemID   string `json:"itemId"`
	Name     string `json:"name"`
	// Deleted lists, after a permanent delete, every container removed.
	Deleted []pipeline.ItemRef `json:"deleted,omitempty"`
}

// RestoreItem brings a trashed project or workspace back intact. A project
// whose workspace is in the trash is refused (`conflict` parent_trashed),
// and so is a workspace whose name a live one took meanwhile (name_taken).
type RestoreItem struct{ containerCmd }

func (c *RestoreItem) Action() string { return CmdRestoreItem }
func (c *RestoreItem) Audit() string  { return AuditContainerRestored }

// UserOnly: an agent restores only pages, folders, issues and comments.
func (c *RestoreItem) UserOnly() {}

func restoreItem(ctx context.Context, tx pipeline.Tx, a access.Actor, c *RestoreItem) (any, error) {
	p := trashPort(tx)
	u, err := c.unit(ctx, p)
	if err != nil {
		return nil, err
	}
	switch c.ItemKind {
	case ItemProject:
		live, err := p.WorkspaceLive(ctx, u.OriginalParentID)
		if err != nil {
			return nil, err
		}
		if !live {
			return nil, shared.Conflict("parent_trashed", "the project's workspace is in the trash: restore it first")
		}
	case ItemWorkspace:
		taken, err := p.LiveWorkspaceNamed(ctx, c.name, c.ItemID)
		if err != nil {
			return nil, err
		}
		if taken {
			return nil, shared.Conflict("name_taken", "another workspace is named %s: rename it first", c.name)
		}
	}
	if err := p.ClearTrashUnit(ctx, u.ID); err != nil {
		return nil, err
	}
	c.affected = []pipeline.ItemRef{{Kind: c.ItemKind, ID: c.ItemID}}
	return RestoredItem{ItemKind: c.ItemKind, ItemID: c.ItemID, Name: c.name}, nil
}

// PurgeItem permanently deletes a trashed project or workspace and
// everything it holds. Only a signed-in user runs it, after the web UI's
// confirmation: API tokens and MCP are refused (owner decision, BEN-39).
type PurgeItem struct{ containerCmd }

func (c *PurgeItem) Action() string { return CmdPurgeItem }
func (c *PurgeItem) Audit() string  { return AuditContainerPurged }
func (c *PurgeItem) UserOnly()      {}

// Affects is empty: nothing is left to bump.
func (c *PurgeItem) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return nil, nil }

// PurgedContainers are the containers deleted, whose grants go next.
func (c *PurgeItem) PurgedContainers() []pipeline.ItemRef { return c.affected }

func purgeItem(ctx context.Context, tx pipeline.Tx, a access.Actor, c *PurgeItem) (any, error) {
	p := trashPort(tx)
	if _, err := c.unit(ctx, p); err != nil {
		return nil, err
	}
	deleted, err := p.PurgeContainer(ctx, c.ItemKind, c.ItemID)
	if err != nil {
		return nil, err
	}
	c.affected = deleted
	return RestoredItem{ItemKind: c.ItemKind, ItemID: c.ItemID, Name: c.name, Deleted: deleted}, nil
}

// TrashedContainer is a project or workspace in a trash, as listed.
type TrashedContainer struct {
	ItemKind    string    `json:"itemKind"`
	ItemID      string    `json:"itemId"`
	Name        string    `json:"name"`
	KeyPrefix   string    `json:"keyPrefix,omitempty"`
	WorkspaceID string    `json:"workspaceId"`
	Issues      int       `json:"issues"`
	Pages       int       `json:"pages"`
	Projects    int       `json:"projects"`
	TrashedBy   string    `json:"trashedBy"`
	ActorLabel  string    `json:"actorLabel"`
	TrashedAt   time.Time `json:"trashedAt"`
}

// TrashedContainers lists the organization's trashed projects and
// workspaces that the actor administers: a project to its workspace's
// admins, a workspace to the organization's. Projects of a trashed
// workspace come back with it and are not listed on their own.
func (r *Reader) TrashedContainers(ctx context.Context, a access.Actor, orgID string) ([]TrashedContainer, error) {
	if !shared.IsUUIDv7(orgID) || !access.Visible(a, access.Target{Kind: "org", ID: orgID, OrgID: orgID}) {
		return nil, pipeline.Errorf(pipeline.CodeNotFound, "organization not found")
	}
	rows, err := r.store.TrashedContainers(ctx, orgID)
	if err != nil {
		return nil, err
	}
	out := []TrashedContainer{}
	for _, t := range rows {
		if access.RoleOn(a, access.Target{Kind: t.ItemKind, ID: t.ItemID, OrgID: orgID}) >= access.RoleAdmin {
			out = append(out, t)
		}
	}
	return out, nil
}

// trashAudit is the audit kind of a trash: containers only.
func trashAudit(kind string) string {
	if container(kind) {
		return AuditContainerTrashed
	}
	return ""
}
