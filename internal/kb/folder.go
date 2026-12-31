package kb

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// FolderPort is the storage of folders and their place in the tree.
type FolderPort interface {
	FolderLookup
	IDLookup
	// FolderAncestors lists the folder and its ancestors (nearest first) in
	// one query, and whether the chain ends at Home.
	FolderAncestors(ctx context.Context, id string) (chain []string, reachesHome bool, err error)
	// FolderNameTaken reports whether another folder under parentID has the
	// folded name.
	FolderNameTaken(ctx context.Context, parentID, fold, exceptID string) (bool, error)
	// InsertFolder stores revision 0: the pipeline's bump makes the first
	// stored revision 1. A sibling name clash on the unique index is
	// `conflict` name_taken.
	InsertFolder(ctx context.Context, f Folder, fold string) error
	SetFolderName(ctx context.Context, id, name, fold string) error
	SetFolderParent(ctx context.Context, id, parentID string) error
}

func folderNameFree(ctx context.Context, p FolderPort, parentID, fold, exceptID string) error {
	taken, err := p.FolderNameTaken(ctx, parentID, fold, exceptID)
	if err != nil {
		return err
	}
	if taken {
		return nameTaken()
	}
	return nil
}

// folderValue is the folder as a recorded value of an item's place.
func folderValue(f Folder) *pipeline.FieldValue {
	return &pipeline.FieldValue{Text: f.Name, ID: f.ID, Kind: KindFolder}
}

// oldFolderValue is folderValue of the folder an item leaves; withheld when it
// can't be read.
func oldFolderValue(ctx context.Context, p FolderLookup, id string) (*pipeline.FieldValue, error) {
	f, ok, err := p.Folder(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return &pipeline.FieldValue{Kind: KindFolder, Withheld: true}, nil
	}
	return folderValue(f), nil
}

// ---- kb.CreateFolder --------------------------------------------------------

// CreateFolder creates a folder under ParentID. It is idempotent by
// FolderID (AD-13): a folder with that id is returned as it is.
type CreateFolder struct {
	orgCmd
	FolderID string `json:"folderId"`
	ParentID string `json:"parentId"`
	Name     string `json:"name"`
}

func (c *CreateFolder) Action() string        { return CmdCreateFolder }
func (c *CreateFolder) Target() access.Target { return c.target(KindFolder, c.ParentID) }

func createFolder(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreateFolder) (any, error) {
	if err := shared.CheckID("folderId", c.FolderID); err != nil {
		return nil, err
	}
	if err := shared.CheckID("parentId", c.ParentID); err != nil {
		return nil, err
	}
	name, fold, err := cleanName(c.Name)
	if err != nil {
		return nil, err
	}
	p := port(tx)
	// AD-13: the same create again returns the folder; any other use of the
	// id (another kind, another place or name, a trashed row) is refused.
	if f, exists, err := p.Folder(ctx, c.FolderID); err != nil {
		return nil, err
	} else if exists && f.ParentID != nil && *f.ParentID == c.ParentID && f.Name == name {
		return itemResult{KindFolder, c.FolderID}, nil
	}
	if err := idFree(ctx, p, c.FolderID); err != nil {
		return nil, err
	}
	parent, err := liveFolder(ctx, p, c.ParentID)
	if err != nil {
		return nil, err
	}
	if err := folderNameFree(ctx, p, parent.ID, fold, c.FolderID); err != nil {
		return nil, err
	}
	t := now()
	f := Folder{
		ID: c.FolderID, WorkspaceID: parent.WorkspaceID, KBID: parent.KBID, ParentID: &parent.ID,
		Name: name, CreatedBy: a.UserID, CreatedAt: t, UpdatedAt: t,
	}
	if err := p.InsertFolder(ctx, f, fold); err != nil {
		return nil, err
	}
	c.changed(KindFolder, f.ID)
	return itemResult{KindFolder, f.ID}, nil
}

// ---- kb.RenameFolder --------------------------------------------------------

// RenameFolder is a field command: last write wins (AD-12).
type RenameFolder struct {
	orgCmd
	FolderID string `json:"folderId"`
	Name     string `json:"name"`
}

func (c *RenameFolder) Action() string        { return CmdRenameFolder }
func (c *RenameFolder) Target() access.Target { return c.target(KindFolder, c.FolderID) }

func renameFolder(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *RenameFolder) (any, error) {
	if err := shared.CheckID("folderId", c.FolderID); err != nil {
		return nil, err
	}
	name, fold, err := cleanName(c.Name)
	if err != nil {
		return nil, err
	}
	p := port(tx)
	f, err := liveFolder(ctx, p, c.FolderID)
	if err != nil {
		return nil, err
	}
	if f.IsHome {
		return nil, shared.Conflict("home", "Home cannot be renamed")
	}
	if f.Name == name {
		return itemResult{KindFolder, f.ID}, nil
	}
	if err := folderNameFree(ctx, p, *f.ParentID, fold, f.ID); err != nil {
		return nil, err
	}
	if err := p.SetFolderName(ctx, f.ID, name, fold); err != nil {
		return nil, err
	}
	c.RecordChange("name", pipeline.TextValue(f.Name), pipeline.TextValue(name))
	c.changed(KindFolder, f.ID)
	return itemResult{KindFolder, f.ID}, nil
}

// ---- kb.MoveFolder ----------------------------------------------------------

// MoveFolder moves a folder under ParentID in the same KB. Home cannot move,
// and a folder cannot move into itself or a descendant (`conflict`).
type MoveFolder struct {
	orgCmd
	FolderID string `json:"folderId"`
	ParentID string `json:"parentId"`
}

func (c *MoveFolder) Action() string        { return CmdMoveFolder }
func (c *MoveFolder) Target() access.Target { return c.target(KindFolder, c.FolderID) }

// MoreTargets: a move needs its action on the destination folder too. A
// malformed destination adds none, so the handler reports `validation`.
func (c *MoveFolder) MoreTargets() []access.Target {
	if !shared.IsUUIDv7(c.ParentID) {
		return nil
	}
	return []access.Target{c.target(KindFolder, c.ParentID)}
}

func moveFolder(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *MoveFolder) (any, error) {
	if err := shared.CheckID("folderId", c.FolderID); err != nil {
		return nil, err
	}
	if err := shared.CheckID("parentId", c.ParentID); err != nil {
		return nil, err
	}
	p := port(tx)
	f, err := liveFolder(ctx, p, c.FolderID)
	if err != nil {
		return nil, err
	}
	if f.IsHome {
		return nil, shared.Conflict("home", "Home cannot move")
	}
	parent, err := liveFolder(ctx, p, c.ParentID)
	if err != nil {
		return nil, err
	}
	if parent.KBID != f.KBID {
		return nil, shared.Invalid("other_kb", "folders move only within their knowledge base")
	}
	if *f.ParentID == parent.ID {
		return itemResult{KindFolder, f.ID}, nil
	}
	// The new parent may not be the folder or below it, and must hang from Home.
	chain, reachesHome, err := p.FolderAncestors(ctx, parent.ID)
	if err != nil {
		return nil, err
	}
	for _, id := range chain {
		if id == f.ID {
			return nil, shared.Conflict("cycle", "a folder cannot move into itself or a folder inside it")
		}
	}
	if !reachesHome {
		return nil, shared.Conflict("detached", "the target folder is not under Home")
	}
	if err := folderNameFree(ctx, p, parent.ID, FoldName(f.Name), f.ID); err != nil {
		return nil, err
	}
	from, err := oldFolderValue(ctx, p, *f.ParentID)
	if err != nil {
		return nil, err
	}
	if err := p.SetFolderParent(ctx, f.ID, parent.ID); err != nil {
		return nil, err
	}
	c.RecordChange("folder", from, folderValue(parent))
	c.changed(KindFolder, f.ID)
	return itemResult{KindFolder, f.ID}, nil
}
