package kb

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

func init() {
	pipeline.RegisterTrashable(KindPage, pageTrash{})
	pipeline.RegisterTrashable(KindFolder, folderTrash{})
}

// TrashPort marks rows as part of a trash unit.
type TrashPort interface {
	NonAIBelowLookup
	// OthersBelow counts the live folders and pages inside the folder, at
	// any depth, that someone other than userID created.
	OthersBelow(ctx context.Context, folderID, userID string) (int, error)
	// StampTrash sets trash_unit_id on the live page, or on the live folder
	// and every live folder and page inside it, and lists them (the root
	// first).
	StampTrash(ctx context.Context, kind, id, unitID string) ([]pipeline.ItemRef, error)
}

// notCreator refuses a trash that the actor's role allows only for what they
// created (AD-4 admin_or_owner).
func notCreator(format string, args ...any) *pipeline.Error {
	return pipeline.Errorf(pipeline.CodeForbidden, format, args...).WithDetails(map[string]any{"reason": "created_by"})
}

// pageTrash stamps one page into a trash unit (AD-28): its creator's, or any
// for an Admin. The Non-AI guard has already refused an agent's trash of a
// Non-AI page.
type pageTrash struct{}

func (pageTrash) Stamp(ctx context.Context, tx pipeline.Tx, r pipeline.TrashRequest) (pipeline.Trashed, error) {
	p := port(tx)
	pg, err := livePage(ctx, p, r.ID)
	if err != nil {
		return pipeline.Trashed{}, err
	}
	if !access.AdminOrOwner(r.Actor, access.Target{Kind: KindPage, ID: r.ID, OrgID: tx.File().OrgID}, pg.CreatedBy) {
		return pipeline.Trashed{}, notCreator("only the page's creator or an Admin may move it to the trash")
	}
	items, err := p.StampTrash(ctx, KindPage, r.ID, r.UnitID)
	return pipeline.Trashed{Items: items, ParentID: pg.FolderID}, err
}

// folderTrash stamps a folder, its live subfolders and their pages into one
// unit. Below Admin, the actor must have created the folder and everything
// in it. Home is never trashed; an agent may not trash a folder holding
// anything Non-AI (the guard covers the folder and its ancestors).
type folderTrash struct{}

func (folderTrash) Stamp(ctx context.Context, tx pipeline.Tx, r pipeline.TrashRequest) (pipeline.Trashed, error) {
	p := port(tx)
	f, err := liveFolder(ctx, p, r.ID)
	if err != nil {
		return pipeline.Trashed{}, err
	}
	if f.IsHome || f.ParentID == nil {
		return pipeline.Trashed{}, shared.Invalid("home", "Home cannot be trashed")
	}
	if err := mayTrashFolder(ctx, p, r.Actor, tx.File().OrgID, f); err != nil {
		return pipeline.Trashed{}, err
	}
	if r.Actor.Kind == access.KindAgent {
		below, err := p.HasNonAIBelow(ctx, r.ID)
		if err != nil {
			return pipeline.Trashed{}, err
		}
		if below {
			return pipeline.Trashed{}, nonAI()
		}
	}
	items, err := p.StampTrash(ctx, KindFolder, r.ID, r.UnitID)
	return pipeline.Trashed{Items: items, ParentID: *f.ParentID}, err
}

// mayTrashFolder checks AD-4's rule for a folder and what goes with it.
func mayTrashFolder(ctx context.Context, p TrashPort, a access.Actor, orgID string, f Folder) error {
	target := access.Target{Kind: KindFolder, ID: f.ID, OrgID: orgID}
	if !access.AdminOrOwner(a, target, f.CreatedBy) {
		return notCreator("only the folder's creator or an Admin may move it to the trash")
	}
	if access.RoleOn(a, target) >= access.RoleAdmin {
		return nil
	}
	others, err := p.OthersBelow(ctx, f.ID, a.UserID)
	if err != nil {
		return err
	}
	if others > 0 {
		return notCreator("%d of the folders and pages inside were created by someone else: only an Admin may trash them with it", others).
			WithDetails(map[string]any{"reason": "created_by", "count": others})
	}
	return nil
}
