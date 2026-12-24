package org

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Container trash (FR-20, FR-21, AD-28, BEN-39): a workspace goes to its
// organization's trash as one unit, an organization to the instance trash.

const (
	CmdTrashOrg   = "org.TrashOrg"
	CmdRestoreOrg = "org.RestoreOrg"
	CmdPurgeOrg   = "org.PurgeOrg"

	AuditOrgTrashed  = "org_trashed"
	AuditOrgRestored = "org_restored"
	AuditOrgPurged   = "org_purged"

	StatusActive  = "active"
	StatusTrashed = "trashed"
)

func init() {
	pipeline.RegisterTrashable(ResourceWorkspace, workspaceTrash{})
	// Owner decision (BEN-39): an organization's admins delete it; only
	// root sees, restores or permanently deletes it.
	pipeline.Register(CmdTrashOrg, access.RoleAdmin, trashOrg)
	pipeline.Register(CmdRestoreOrg, access.RoleRoot, restoreOrg)
	pipeline.Register(CmdPurgeOrg, access.RoleRoot, purgeOrg)
}

// workspaceTrash stamps a workspace into a trash unit. Only the workspace
// row is stamped: its KB, pages and projects are hidden through it and come
// back with it. An organization keeps at least one workspace.
type workspaceTrash struct{}

func (workspaceTrash) Stamp(ctx context.Context, tx pipeline.Tx, r pipeline.TrashRequest) (pipeline.Trashed, error) {
	f := orgFilePort(tx)
	ws, err := f.Workspaces(ctx)
	if err != nil {
		return pipeline.Trashed{}, err
	}
	found := false
	for _, w := range ws {
		found = found || w.ID == r.ID
	}
	if !found {
		return pipeline.Trashed{}, pipeline.Errorf(pipeline.CodeNotFound, "workspace not found")
	}
	if len(ws) == 1 {
		return pipeline.Trashed{}, pipeline.Errorf(pipeline.CodeConflict, "an organization keeps at least one workspace").
			WithDetails(map[string]any{"reason": "last"})
	}
	if err := f.StampWorkspaceTrash(ctx, r.ID, r.UnitID); err != nil {
		return pipeline.Trashed{}, err
	}
	o, _, err := f.Org(ctx)
	if err != nil {
		return pipeline.Trashed{}, err
	}
	return pipeline.Trashed{Items: []pipeline.ItemRef{{Kind: ResourceWorkspace, ID: r.ID}}, ParentID: o.ID}, nil
}

// orgTrashCmd is an instance command about one registered organization.
type orgTrashCmd struct {
	instanceCmd
	OrgID string `json:"orgId"`

	name string
}

func (c *orgTrashCmd) AuditDetails() map[string]any {
	return map[string]any{"orgId": c.OrgID, "name": c.name}
}

// OrgTrashResult is the organization a trash command moved.
type OrgTrashResult struct {
	OrgID  string `json:"orgId"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// registered reads the org's registry row; a missing one is `not_found`.
func (c *orgTrashCmd) registered(ctx context.Context, p InstancePort) (RegistryOrg, error) {
	if !shared.IsUUIDv7(c.OrgID) {
		return RegistryOrg{}, shared.Invalid("org_id", "orgId must be a lowercase UUIDv7")
	}
	r, ok, err := p.RegistryOrg(ctx, c.OrgID)
	if err != nil {
		return r, err
	}
	if !ok {
		return r, pipeline.Errorf(pipeline.CodeNotFound, "organization not found")
	}
	c.name = r.Name
	return r, nil
}

// TrashOrg moves an organization to the instance trash. After the commit
// its file moves to data/trash/orgs/ (AD-28); until restored nobody, root
// included, reaches what it holds.
type TrashOrg struct{ orgTrashCmd }

func (c *TrashOrg) Action() string { return CmdTrashOrg }
func (c *TrashOrg) Target() access.Target {
	return access.Target{Kind: ResourceOrg, ID: c.OrgID, OrgID: c.OrgID}
}
func (c *TrashOrg) Audit() string { return AuditOrgTrashed }

// UserOnly: an agent trashes only pages, folders, issues and comments.
func (c *TrashOrg) UserOnly() {}

// TrashedOrgID is the organization whose file leaves data/orgs/.
func (c *TrashOrg) TrashedOrgID() string { return c.OrgID }

func trashOrg(ctx context.Context, tx pipeline.Tx, a access.Actor, c *TrashOrg) (any, error) {
	p := instancePort(tx)
	r, err := c.registered(ctx, p)
	if err != nil {
		return nil, err
	}
	if r.Status != StatusActive {
		return nil, pipeline.Errorf(pipeline.CodeNotFound, "organization not found")
	}
	if err := p.SetOrgStatus(ctx, c.OrgID, StatusTrashed, a.UserID, a.Label(), now()); err != nil {
		return nil, err
	}
	return OrgTrashResult{OrgID: r.ID, Name: r.Name, Status: StatusTrashed}, nil
}

// RestoreOrg brings an organization back from the instance trash, intact.
type RestoreOrg struct{ orgTrashCmd }

func (c *RestoreOrg) Action() string { return CmdRestoreOrg }
func (c *RestoreOrg) Audit() string  { return AuditOrgRestored }

// UserOnly: an agent restores only pages, folders, issues and comments.
func (c *RestoreOrg) UserOnly() {}

// RestoredOrgID is the organization whose file returns to data/orgs/.
func (c *RestoreOrg) RestoredOrgID() string { return c.OrgID }

func restoreOrg(ctx context.Context, tx pipeline.Tx, a access.Actor, c *RestoreOrg) (any, error) {
	p := instancePort(tx)
	r, err := c.registered(ctx, p)
	if err != nil {
		return nil, err
	}
	if r.Status != StatusTrashed {
		return nil, notTrashed("organization")
	}
	if err := p.SetOrgStatus(ctx, c.OrgID, StatusActive, "", "", time.Time{}); err != nil {
		return nil, err
	}
	return OrgTrashResult{OrgID: r.ID, Name: r.Name, Status: StatusActive}, nil
}

// PurgeOrg deletes a trashed organization for good: its registry row, its
// grants and, after the commit, its file. Only a signed-in user (root) runs
// it: API tokens and MCP are refused (owner decision, BEN-39).
type PurgeOrg struct{ orgTrashCmd }

func (c *PurgeOrg) Action() string { return CmdPurgeOrg }
func (c *PurgeOrg) Audit() string  { return AuditOrgPurged }
func (c *PurgeOrg) UserOnly()      {}

// PurgedOrgID is the organization whose trashed file is deleted.
func (c *PurgeOrg) PurgedOrgID() string { return c.OrgID }

func purgeOrg(ctx context.Context, tx pipeline.Tx, a access.Actor, c *PurgeOrg) (any, error) {
	p := instancePort(tx)
	r, err := c.registered(ctx, p)
	if err != nil {
		return nil, err
	}
	if r.Status != StatusTrashed {
		return nil, notTrashed("organization")
	}
	if err := p.DeleteRegistry(ctx, c.OrgID); err != nil {
		return nil, err
	}
	return OrgTrashResult{OrgID: r.ID, Name: r.Name, Status: "deleted"}, nil
}

func notTrashed(kind string) error {
	return pipeline.Errorf(pipeline.CodeConflict, "the %s is not in the trash", kind).
		WithDetails(map[string]any{"reason": "not_trashed"})
}

// TrashedOrg is an organization in the instance trash.
type TrashedOrg struct {
	ID           string    `json:"orgId"`
	Name         string    `json:"name"`
	TrashedBy    string    `json:"trashedBy"`
	TrashedLabel string    `json:"trashedLabel"`
	TrashedAt    time.Time `json:"trashedAt"`
}
