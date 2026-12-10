package kb

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func init() {
	pipeline.RegisterTrashable(KindPage, pageTrash{})
	pipeline.RegisterTrashable(KindFolder, folderTrash{})
}

// pageTrash stamps one page into a trash unit (AD-28). The Non-AI guard
// has already refused an agent's trash of a Non-AI page.
type pageTrash struct{}

func (pageTrash) Stamp(ctx context.Context, tx pipeline.Tx, r pipeline.TrashRequest) (pipeline.Trashed, error) {
	p := port(tx)
	pg, ok, err := p.PageMeta(ctx, r.ID)
	if err != nil {
		return pipeline.Trashed{}, err
	}
	if !ok {
		return pipeline.Trashed{}, notFound(KindPage)
	}
	items, err := p.StampTrash(ctx, KindPage, r.ID, r.UnitID)
	return pipeline.Trashed{Items: items, ParentID: pg.FolderID}, err
}

// folderTrash stamps a folder, its live subfolders and their pages into one
// unit. Home is never trashed; an agent may not trash a folder holding
// anything Non-AI (the guard covers the folder and its ancestors).
type folderTrash struct{}

func (folderTrash) Stamp(ctx context.Context, tx pipeline.Tx, r pipeline.TrashRequest) (pipeline.Trashed, error) {
	p := port(tx)
	f, ok, err := p.Folder(ctx, r.ID)
	if err != nil {
		return pipeline.Trashed{}, err
	}
	if !ok {
		return pipeline.Trashed{}, notFound(KindFolder)
	}
	if f.IsHome || f.ParentID == nil {
		return pipeline.Trashed{}, invalid("home", "Home cannot be trashed")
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
