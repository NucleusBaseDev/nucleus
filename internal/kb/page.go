package kb

import (
	"context"
	"encoding/json"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// PagePort is the storage of pages and their place in the tree.
type PagePort interface {
	PageLookup
	IDLookup
	// PageNameTaken reports whether another page in folderID has the folded
	// name.
	PageNameTaken(ctx context.Context, folderID, fold, exceptID string) (bool, error)
	// InsertPage stores revision 0 and content_revision 0: the pipeline's
	// bump makes the first stored revision 1. A sibling name clash on the
	// unique index is `conflict` name_taken.
	InsertPage(ctx context.Context, p PageMeta, fold string, content json.RawMessage) error
	SetPageName(ctx context.Context, id, name, fold string) error
	SetPageFolder(ctx context.Context, id, folderID string) error
}

func pageNameFree(ctx context.Context, p PagePort, folderID, fold, exceptID string) error {
	taken, err := p.PageNameTaken(ctx, folderID, fold, exceptID)
	if err != nil {
		return err
	}
	if taken {
		return nameTaken()
	}
	return nil
}

// ---- kb.CreatePage ----------------------------------------------------------

// CreatePage creates a page in FolderID with an optional tree or Markdown
// (an empty tree otherwise), or as a copy of the template TemplateID
// (templates.go). It is idempotent by PageID (AD-13).
type CreatePage struct {
	orgCmd
	PageID   string          `json:"pageId"`
	FolderID string          `json:"folderId"`
	Name     string          `json:"name"`
	Content  json.RawMessage `json:"content,omitempty"`
	// Markdown is the content as Markdown, instead of Content.
	Markdown *string `json:"markdown,omitempty"`
	// TemplateID is a template page to copy, instead of Content or Markdown;
	// Name may then be empty for the template's name.
	TemplateID string `json:"templateId,omitempty"`

	json shared.PreparedJSON
}

// Precompute validates a JSON tree before the write transaction,
// so a slow parse holds no write lock.
func (c *CreatePage) Precompute(ctx context.Context) {
	if c.Markdown == nil {
		c.json.Prepare(ctx, c.Content)
	}
}

func (c *CreatePage) Action() string        { return CmdCreatePage }
func (c *CreatePage) Target() access.Target { return c.target(KindFolder, c.FolderID) }

// ChangesContent: a created page's tree is new, so it starts at
// content_revision 1.
func (c *CreatePage) ChangesContent(item pipeline.ItemRef) bool { return item.Kind == KindPage }

func createPage(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreatePage) (any, error) {
	if err := shared.CheckID("pageId", c.PageID); err != nil {
		return nil, err
	}
	if err := shared.CheckID("folderId", c.FolderID); err != nil {
		return nil, err
	}
	if c.TemplateID != "" {
		return createFromTemplate(ctx, tx, a, c)
	}
	name, fold, err := cleanName(c.Name)
	if err != nil {
		return nil, err
	}
	content, err := c.tree()
	if err != nil {
		return nil, err
	}
	p := port(tx)
	if pg, exists, err := p.PageMeta(ctx, c.PageID); err != nil {
		return nil, err
	} else if exists && pg.FolderID == c.FolderID && pg.Name == name {
		return itemResult{KindPage, c.PageID}, nil
	}
	if err := idFree(ctx, p, c.PageID); err != nil {
		return nil, err
	}
	folder, err := liveFolder(ctx, p, c.FolderID)
	if err != nil {
		return nil, err
	}
	if err := pageNameFree(ctx, p, folder.ID, fold, c.PageID); err != nil {
		return nil, err
	}
	var warnings []string
	if c.Markdown != nil {
		if content, err = fromMarkdown(ctx, p, a, c.OrgID, folder.WorkspaceID, c.PageID, nil, *c.Markdown, &warnings); err != nil {
			return nil, err
		}
	}
	if err := checkContent(ctx, p, a, c.OrgID, c.PageID, nil, content); err != nil {
		return nil, err
	}
	return c.insert(ctx, p, a, folder, name, fold, content, warnings)
}

// tree is the content given as a tree, or the empty one without it.
func (c *CreatePage) tree() (json.RawMessage, error) {
	if shared.Absent(c.Content) {
		return emptyDoc, nil
	}
	if c.Markdown != nil {
		return nil, bothContents()
	}
	return c.json.Canonical(c.Content)
}

// insert stores the new page in folder.
func (c *CreatePage) insert(ctx context.Context, p PagePort, a access.Actor, folder Folder, name, fold string, content json.RawMessage, warnings []string) (any, error) {
	t := now()
	pg := PageMeta{
		ID: c.PageID, WorkspaceID: folder.WorkspaceID, FolderID: folder.ID, Name: name,
		CreatedBy: a.UserID, CreatedAt: t, UpdatedAt: t,
	}
	if err := p.InsertPage(ctx, pg, fold, content); err != nil {
		return nil, err
	}
	c.changed(KindPage, pg.ID)
	c.Wrote(pipeline.ItemRef{Kind: KindPage, ID: pg.ID}, content)
	return contentResult{itemResult{KindPage, pg.ID}, &c.ContentWrites, warnings}, nil
}

// ---- kb.RenamePage ----------------------------------------------------------

// RenamePage is a field command: last write wins (AD-12).
type RenamePage struct {
	orgCmd
	PageID string `json:"pageId"`
	Name   string `json:"name"`
}

func (c *RenamePage) Action() string        { return CmdRenamePage }
func (c *RenamePage) Target() access.Target { return c.target(KindPage, c.PageID) }

func renamePage(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *RenamePage) (any, error) {
	if err := shared.CheckID("pageId", c.PageID); err != nil {
		return nil, err
	}
	name, fold, err := cleanName(c.Name)
	if err != nil {
		return nil, err
	}
	p := port(tx)
	pg, err := livePage(ctx, p, c.PageID)
	if err != nil {
		return nil, err
	}
	if pg.Name == name {
		return itemResult{KindPage, pg.ID}, nil
	}
	if err := pageNameFree(ctx, p, pg.FolderID, fold, pg.ID); err != nil {
		return nil, err
	}
	if err := p.SetPageName(ctx, pg.ID, name, fold); err != nil {
		return nil, err
	}
	c.RecordChange("name", pipeline.TextValue(pg.Name), pipeline.TextValue(name))
	c.changed(KindPage, pg.ID)
	return itemResult{KindPage, pg.ID}, nil
}

// ---- kb.MovePage ------------------------------------------------------------

// MovePage moves a page into FolderID in the same KB; a field command.
type MovePage struct {
	orgCmd
	PageID   string `json:"pageId"`
	FolderID string `json:"folderId"`
}

func (c *MovePage) Action() string        { return CmdMovePage }
func (c *MovePage) Target() access.Target { return c.target(KindPage, c.PageID) }

// MoreTargets: a move needs its action on the destination folder too. A
// malformed destination adds none, so the handler reports `validation`.
func (c *MovePage) MoreTargets() []access.Target {
	if !shared.IsUUIDv7(c.FolderID) {
		return nil
	}
	return []access.Target{c.target(KindFolder, c.FolderID)}
}

func movePage(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *MovePage) (any, error) {
	if err := shared.CheckID("pageId", c.PageID); err != nil {
		return nil, err
	}
	if err := shared.CheckID("folderId", c.FolderID); err != nil {
		return nil, err
	}
	p := port(tx)
	pg, err := livePage(ctx, p, c.PageID)
	if err != nil {
		return nil, err
	}
	folder, err := liveFolder(ctx, p, c.FolderID)
	if err != nil {
		return nil, err
	}
	if folder.WorkspaceID != pg.WorkspaceID {
		return nil, shared.Invalid("other_kb", "pages move only within their knowledge base")
	}
	if folder.ID == pg.FolderID {
		return itemResult{KindPage, pg.ID}, nil
	}
	if err := pageNameFree(ctx, p, folder.ID, FoldName(pg.Name), pg.ID); err != nil {
		return nil, err
	}
	from, err := oldFolderValue(ctx, p, pg.FolderID)
	if err != nil {
		return nil, err
	}
	if err := p.SetPageFolder(ctx, pg.ID, folder.ID); err != nil {
		return nil, err
	}
	c.RecordChange("folder", from, folderValue(folder))
	c.changed(KindPage, pg.ID)
	return itemResult{KindPage, pg.ID}, nil
}
