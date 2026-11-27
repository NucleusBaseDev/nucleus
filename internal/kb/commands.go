package kb

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func init() {
	// Editor actions (AD-4): create, rename and move folders and pages, and
	// write page content. Root passes through the access bypass.
	pipeline.Register(CmdCreateFolder, access.RoleEditor, createFolder)
	pipeline.Register(CmdRenameFolder, access.RoleEditor, renameFolder)
	pipeline.Register(CmdMoveFolder, access.RoleEditor, moveFolder)
	pipeline.Register(CmdCreatePage, access.RoleEditor, createPage)
	pipeline.Register(CmdRenamePage, access.RoleEditor, renamePage)
	pipeline.Register(CmdMovePage, access.RoleEditor, movePage)
	pipeline.Register(CmdUpdatePageContent, access.RoleEditor, updatePageContent)
	pipeline.RegisterRevisions(KindFolder, revisions{})
	pipeline.RegisterRevisions(KindPage, revisions{})
}

var now = func() time.Time { return time.Now().UTC() }

func port(tx pipeline.Tx) Port { return tx.Port(PortKB).(Port) }

// emptyDoc is the content of a page created without any.
var emptyDoc = json.RawMessage(`{"content":[],"schemaVersion":1}`)

// orgCmd holds what every kb command shares: the org file it writes, its
// version policy, no audit row, and the items its handler changed.
type orgCmd struct {
	OrgID string `json:"orgId"`

	affected []pipeline.ItemRef
	// The trees the handler stored, handed to the derived-data step (AD-24).
	pipeline.ContentWrites
	// The undo the versions hook records for an agent write (AD-34).
	pipeline.VersionInverse
}

func (c *orgCmd) File() pipeline.FileRef                          { return pipeline.OrgFile(c.OrgID) }
func (c *orgCmd) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return c.affected, nil }
func (c *orgCmd) MutatesItem() bool                               { return true }

// History: an item write is versioned when an agent makes it (AD-11); a
// user's autosave or field change never is.
func (c *orgCmd) History() pipeline.HistoryPolicy { return pipeline.HistoryContent }
func (c *orgCmd) Audit() string                   { return "" }

func (c *orgCmd) target(kind, id string) access.Target {
	return access.Target{Kind: kind, ID: id, OrgID: c.OrgID}
}

func (c *orgCmd) changed(kind, id string) {
	c.affected = append(c.affected, pipeline.ItemRef{Kind: kind, ID: id})
}

// ---- errors and validation --------------------------------------------------

func invalid(reason, format string, args ...any) error {
	return pipeline.Errorf(pipeline.CodeValidation, format, args...).WithDetails(map[string]any{"reason": reason})
}

func conflict(reason, format string, args ...any) error {
	return pipeline.Errorf(pipeline.CodeConflict, format, args...).WithDetails(map[string]any{"reason": reason})
}

func notFound(kind string) error { return pipeline.Errorf(pipeline.CodeNotFound, "%s not found", kind) }

func isUUIDv7(s string) bool {
	id, err := uuid.Parse(s)
	return err == nil && id.String() == s && id[6]>>4 == 7 && id[8]&0xc0 == 0x80
}

func checkID(field, s string) error {
	if !isUUIDv7(s) {
		return invalid(field, "%s must be a lowercase UUIDv7", field)
	}
	return nil
}

// cleanName trims a folder or page name and checks it: 1 to MaxNameLen
// characters, not only whitespace or format characters, no "/" (the AD-9
// page path separator) and no control characters. fold is the form names
// are unique by.
func cleanName(s string) (name, fold string, err error) {
	name = strings.TrimFunc(norm.NFC.String(s), invisible)
	switch n := utf8.RuneCountInString(name); {
	case n == 0 || strings.IndexFunc(name, func(r rune) bool { return !invisible(r) }) < 0:
		return "", "", invalid("name_empty", "name is empty")
	case n > MaxNameLen:
		return "", "", invalid("name_long", "name is over %d characters", MaxNameLen)
	case strings.ContainsRune(name, '/'):
		return "", "", invalid("name_slash", "name contains /")
	case strings.ContainsFunc(name, unicode.IsControl):
		return "", "", invalid("name_control", "name contains a control character")
	}
	return name, FoldName(name), nil
}

// invisible: whitespace and format (Cf) characters, trimmed from names.
func invisible(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) }

// FoldName is the case-insensitive key folder and page names are unique by:
// NFC, then full Unicode case folding. It is computed only here; storage
// keeps it in name_fold.
func FoldName(name string) string {
	return norm.NFC.String(cases.Fold().String(norm.NFC.String(name)))
}

func foldName(name string) string { return FoldName(name) }

func nameTaken() error {
	return conflict("name_taken", "the name is already used here")
}

// MaxContentBytes caps a page's canonical tree.
const MaxContentBytes = 2 << 20

// canonicalContent validates a tree with doc.ParseJSON and returns its
// canonical JSON; an invalid tree is `validation` naming the node path, one
// over MaxContentBytes `too_large`.
func canonicalContent(raw json.RawMessage) (json.RawMessage, error) {
	d, err := doc.ParseJSON(raw)
	if err != nil {
		var ve *doc.ValidationError
		if errors.As(err, &ve) {
			return nil, pipeline.Errorf(pipeline.CodeValidation, "content: %s", ve.Message).
				WithDetails(map[string]any{"reason": "content", "path": ve.Path})
		}
		return nil, err
	}
	b, err := doc.MarshalJSON(d)
	if err == nil && len(b) > MaxContentBytes {
		return nil, pipeline.Errorf(pipeline.CodeTooLarge, "content is over %d bytes", MaxContentBytes)
	}
	return b, err
}

func absent(raw json.RawMessage) bool {
	t := bytes.TrimSpace(raw)
	return len(t) == 0 || bytes.Equal(t, []byte("null"))
}

// ---- lookups ----------------------------------------------------------------

// liveFolder and livePage read an item whose workspace's KB is enabled and
// not trashed; anything else is `not_found`, as for reads.
func liveFolder(ctx context.Context, p Port, id string) (Folder, error) {
	f, ok, err := p.Folder(ctx, id)
	if err == nil && ok {
		ok, err = p.KBEnabled(ctx, f.WorkspaceID)
	}
	if err != nil {
		return Folder{}, err
	}
	if !ok {
		return Folder{}, notFound(KindFolder)
	}
	return f, nil
}

func livePage(ctx context.Context, p Port, id string) (PageMeta, error) {
	pg, ok, err := p.PageMeta(ctx, id)
	if err == nil && ok {
		ok, err = p.KBEnabled(ctx, pg.WorkspaceID)
	}
	if err != nil {
		return PageMeta{}, err
	}
	if !ok {
		return PageMeta{}, notFound(KindPage)
	}
	return pg, nil
}

func idTaken() error { return conflict("id_taken", "the id names another item") }

// itemResult is a command's result: the item's row as stored once every
// write step (the revision bump included) ran.
type itemResult struct {
	kind, id string
}

func (r itemResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	if r.kind == KindFolder {
		return liveFolder(ctx, port(tx), r.id)
	}
	return livePage(ctx, port(tx), r.id)
}

// PageWritten is the result of a content write (kb.CreatePage,
// kb.UpdatePageContent): the page's row and the items whose link reads
// (backlinks, linked pages) the write changed, so clients refresh only
// those.
type PageWritten struct {
	PageMeta
	LinksChanged []pipeline.ItemRef `json:"linksChanged,omitempty"`
}

type contentResult struct {
	itemResult
	w *pipeline.ContentWrites
}

func (r contentResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	pg, err := livePage(ctx, port(tx), r.id)
	if err != nil {
		return nil, err
	}
	return PageWritten{PageMeta: pg, LinksChanged: r.w.Changed(pipeline.DerivedLinks)}, nil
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
	if err := checkID("folderId", c.FolderID); err != nil {
		return nil, err
	}
	if err := checkID("parentId", c.ParentID); err != nil {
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
	if used, err := p.IDUsed(ctx, c.FolderID); err != nil {
		return nil, err
	} else if used {
		return nil, idTaken()
	}
	parent, err := liveFolder(ctx, p, c.ParentID)
	if err != nil {
		return nil, err
	}
	if taken, err := p.FolderNameTaken(ctx, parent.ID, fold, c.FolderID); err != nil {
		return nil, err
	} else if taken {
		return nil, nameTaken()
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
	if err := checkID("folderId", c.FolderID); err != nil {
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
		return nil, conflict("home", "Home cannot be renamed")
	}
	if f.Name == name {
		return itemResult{KindFolder, f.ID}, nil
	}
	if taken, err := p.FolderNameTaken(ctx, *f.ParentID, fold, f.ID); err != nil {
		return nil, err
	} else if taken {
		return nil, nameTaken()
	}
	if err := p.SetFolderName(ctx, f.ID, name, fold); err != nil {
		return nil, err
	}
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

func moveFolder(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *MoveFolder) (any, error) {
	if err := checkID("folderId", c.FolderID); err != nil {
		return nil, err
	}
	if err := checkID("parentId", c.ParentID); err != nil {
		return nil, err
	}
	p := port(tx)
	f, err := liveFolder(ctx, p, c.FolderID)
	if err != nil {
		return nil, err
	}
	if f.IsHome {
		return nil, conflict("home", "Home cannot move")
	}
	parent, err := liveFolder(ctx, p, c.ParentID)
	if err != nil {
		return nil, err
	}
	if parent.KBID != f.KBID {
		return nil, invalid("other_kb", "folders move only within their knowledge base")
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
			return nil, conflict("cycle", "a folder cannot move into itself or a folder inside it")
		}
	}
	if !reachesHome {
		return nil, conflict("detached", "the target folder is not under Home")
	}
	fold := foldName(f.Name)
	if taken, err := p.FolderNameTaken(ctx, parent.ID, fold, f.ID); err != nil {
		return nil, err
	} else if taken {
		return nil, nameTaken()
	}
	if err := p.SetFolderParent(ctx, f.ID, parent.ID); err != nil {
		return nil, err
	}
	c.changed(KindFolder, f.ID)
	return itemResult{KindFolder, f.ID}, nil
}

// ---- kb.CreatePage ----------------------------------------------------------

// CreatePage creates a page in FolderID with an optional tree (an empty
// tree otherwise). It is idempotent by PageID (AD-13).
type CreatePage struct {
	orgCmd
	PageID   string          `json:"pageId"`
	FolderID string          `json:"folderId"`
	Name     string          `json:"name"`
	Content  json.RawMessage `json:"content,omitempty"`
}

func (c *CreatePage) Action() string        { return CmdCreatePage }
func (c *CreatePage) Target() access.Target { return c.target(KindFolder, c.FolderID) }

// ChangesContent: a created page's tree is new, so it starts at
// content_revision 1.
func (c *CreatePage) ChangesContent(item pipeline.ItemRef) bool { return item.Kind == KindPage }

func createPage(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreatePage) (any, error) {
	if err := checkID("pageId", c.PageID); err != nil {
		return nil, err
	}
	if err := checkID("folderId", c.FolderID); err != nil {
		return nil, err
	}
	name, fold, err := cleanName(c.Name)
	if err != nil {
		return nil, err
	}
	content := emptyDoc
	if !absent(c.Content) {
		if content, err = canonicalContent(c.Content); err != nil {
			return nil, err
		}
	}
	p := port(tx)
	if pg, exists, err := p.PageMeta(ctx, c.PageID); err != nil {
		return nil, err
	} else if exists && pg.FolderID == c.FolderID && pg.Name == name {
		return itemResult{KindPage, c.PageID}, nil
	}
	if used, err := p.IDUsed(ctx, c.PageID); err != nil {
		return nil, err
	} else if used {
		return nil, idTaken()
	}
	folder, err := liveFolder(ctx, p, c.FolderID)
	if err != nil {
		return nil, err
	}
	if taken, err := p.PageNameTaken(ctx, folder.ID, fold, c.PageID); err != nil {
		return nil, err
	} else if taken {
		return nil, nameTaken()
	}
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
	return contentResult{itemResult{KindPage, pg.ID}, &c.ContentWrites}, nil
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
	if err := checkID("pageId", c.PageID); err != nil {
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
	if taken, err := p.PageNameTaken(ctx, pg.FolderID, fold, pg.ID); err != nil {
		return nil, err
	} else if taken {
		return nil, nameTaken()
	}
	if err := p.SetPageName(ctx, pg.ID, name, fold); err != nil {
		return nil, err
	}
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

func movePage(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *MovePage) (any, error) {
	if err := checkID("pageId", c.PageID); err != nil {
		return nil, err
	}
	if err := checkID("folderId", c.FolderID); err != nil {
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
		return nil, invalid("other_kb", "pages move only within their knowledge base")
	}
	if folder.ID == pg.FolderID {
		return itemResult{KindPage, pg.ID}, nil
	}
	if taken, err := p.PageNameTaken(ctx, folder.ID, foldName(pg.Name), pg.ID); err != nil {
		return nil, err
	} else if taken {
		return nil, nameTaken()
	}
	if err := p.SetPageFolder(ctx, pg.ID, folder.ID); err != nil {
		return nil, err
	}
	c.changed(KindPage, pg.ID)
	return itemResult{KindPage, pg.ID}, nil
}

// ---- kb.UpdatePageContent ---------------------------------------------------

// UpdatePageContent replaces a page's tree. It is a strict content write
// (AD-10, AD-12): the pipeline's revision check refuses an old
// BaseContentRevision with `stale_revision` carrying the latest
// contentRevision and content, before the handler runs.
type UpdatePageContent struct {
	orgCmd
	PageID              string          `json:"pageId"`
	BaseContentRevision int64           `json:"baseContentRevision"`
	Content             json.RawMessage `json:"content"`
}

func (c *UpdatePageContent) Action() string        { return CmdUpdatePageContent }
func (c *UpdatePageContent) Target() access.Target { return c.target(KindPage, c.PageID) }
func (c *UpdatePageContent) ContentBase() (pipeline.ItemRef, int64) {
	return pipeline.ItemRef{Kind: KindPage, ID: c.PageID}, c.BaseContentRevision
}
func (c *UpdatePageContent) ChangesContent(item pipeline.ItemRef) bool { return item.Kind == KindPage }

func updatePageContent(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *UpdatePageContent) (any, error) {
	if absent(c.Content) {
		return nil, invalid("content", "content is required")
	}
	content, err := canonicalContent(c.Content)
	if err != nil {
		return nil, err
	}
	p := port(tx)
	pg, err := livePage(ctx, p, c.PageID)
	if err != nil {
		return nil, err
	}
	// The same tree again changes nothing and bumps nothing.
	if stored, _, _, err := p.PageContent(ctx, pg.ID); err != nil {
		return nil, err
	} else if bytes.Equal(stored, content) {
		return itemResult{KindPage, pg.ID}, nil
	}
	if err := p.SetPageContent(ctx, pg.ID, content); err != nil {
		return nil, err
	}
	c.changed(KindPage, pg.ID)
	c.Wrote(pipeline.ItemRef{Kind: KindPage, ID: pg.ID}, content)
	return contentResult{itemResult{KindPage, pg.ID}, &c.ContentWrites}, nil
}

// ---- revision steps ---------------------------------------------------------

// revisions are the pipeline's AD-10 steps for folders and pages.
type revisions struct{}

func (revisions) CheckContent(ctx context.Context, tx pipeline.Tx, cmd pipeline.Command, item pipeline.ItemRef, base int64) error {
	if item.Kind != KindPage {
		return pipeline.Errorf(pipeline.CodeValidation, "%s has no content", item.Kind)
	}
	if err := checkID("pageId", item.ID); err != nil {
		return err
	}
	content, rev, ok, err := port(tx).PageContent(ctx, item.ID)
	if err != nil {
		return err
	}
	if !ok {
		return notFound(KindPage)
	}
	if rev != base {
		// This write's tree is already the page's (a retry whose first answer
		// was lost, or another tab saving the same tree): not stale, and the
		// handler then bumps nothing.
		if u, ok := cmd.(*UpdatePageContent); ok && !absent(u.Content) {
			if mine, err := canonicalContent(u.Content); err == nil && bytes.Equal(mine, content) {
				return nil
			}
		}
		return pipeline.Errorf(pipeline.CodeStaleRevision, "page content is at revision %d, not %d", rev, base).
			WithDetails(map[string]any{"contentRevision": rev, "content": content})
	}
	return nil
}

func (revisions) Bump(ctx context.Context, tx pipeline.Tx, item pipeline.ItemRef, content bool) error {
	return port(tx).Bump(ctx, item.Kind, item.ID, content && item.Kind == KindPage, now())
}
