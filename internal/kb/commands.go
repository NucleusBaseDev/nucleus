package kb

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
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
	pipeline.Register(CmdLinkPage, access.RoleEditor, linkPage)
	pipeline.Register(CmdUpdatePageSection, access.RoleEditor, updatePageSection)
	pipeline.Register(CmdSetFolderPurpose, access.RoleEditor, setFolderPurpose)
	// AD-4: setting a tag is an Editor action, removing one an Admin action.
	pipeline.Register(CmdSetAITag, access.RoleEditor, setAITag)
	pipeline.Register(CmdSetUserAITag, access.RoleEditor, setUserAITag)
	pipeline.Register(CmdSetNonAITag, access.RoleEditor, setNonAITag)
	pipeline.Register(CmdRemoveTag, access.RoleAdmin, removeTag)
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
	// The values the handler changed, for the activity.
	pipeline.FieldChanges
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

// ---- names ------------------------------------------------------------------

// cleanName trims a folder or page name and checks it: 1 to MaxNameLen
// characters, not only whitespace or format characters, no "/" (the AD-9
// page path separator) and no control characters. fold is the form names
// are unique by.
func cleanName(s string) (name, fold string, err error) {
	name = strings.TrimFunc(norm.NFC.String(s), shared.Invisible)
	switch n := utf8.RuneCountInString(name); {
	case n == 0 || strings.IndexFunc(name, func(r rune) bool { return !shared.Invisible(r) }) < 0:
		return "", "", shared.Invalid("name_empty", "name is empty")
	case n > MaxNameLen:
		return "", "", shared.Invalid("name_long", "name is over %d characters", MaxNameLen)
	case strings.ContainsRune(name, '/'):
		return "", "", shared.Invalid("name_slash", "name contains /")
	case strings.ContainsFunc(name, unicode.IsControl):
		return "", "", shared.Invalid("name_control", "name contains a control character")
	}
	return name, FoldName(name), nil
}

// FoldName is the case-insensitive key folder and page names are unique by:
// NFC, then full Unicode case folding. It is computed only here; storage
// keeps it in name_fold.
func FoldName(name string) string {
	return norm.NFC.String(cases.Fold().String(norm.NFC.String(name)))
}

func nameTaken() error {
	return shared.Conflict("name_taken", "the name is already used here")
}

// ---- lookups ----------------------------------------------------------------

// KBLookup tells whether a workspace has a knowledge base.
type KBLookup interface {
	// KBEnabled reports whether the workspace exists, is not trashed and has
	// its KB enabled.
	KBEnabled(ctx context.Context, workspaceID string) (bool, error)
}

// FolderLookup reads a live folder.
type FolderLookup interface {
	KBLookup
	Folder(ctx context.Context, id string) (Folder, bool, error)
}

// PageLookup reads a live page without its content.
type PageLookup interface {
	KBLookup
	PageMeta(ctx context.Context, id string) (PageMeta, bool, error)
}

// IDLookup finds whether a client-chosen id is free.
type IDLookup interface {
	// IDUsed reports whether any folder or page row, trashed ones included,
	// has the id.
	IDUsed(ctx context.Context, id string) (bool, error)
}

func idFree(ctx context.Context, p IDLookup, id string) error {
	used, err := p.IDUsed(ctx, id)
	if err != nil {
		return err
	}
	if used {
		return shared.IDTaken()
	}
	return nil
}

// liveFolder and livePage read an item whose workspace's KB is enabled and
// not trashed; anything else is `not_found`, as for reads.
func liveFolder(ctx context.Context, p FolderLookup, id string) (Folder, error) {
	f, ok, err := p.Folder(ctx, id)
	if err == nil && ok {
		ok, err = p.KBEnabled(ctx, f.WorkspaceID)
	}
	if err != nil {
		return Folder{}, err
	}
	if !ok {
		return Folder{}, shared.NotFound(KindFolder)
	}
	return f, nil
}

func livePage(ctx context.Context, p PageLookup, id string) (PageMeta, error) {
	pg, ok, err := p.PageMeta(ctx, id)
	if err == nil && ok {
		ok, err = p.KBEnabled(ctx, pg.WorkspaceID)
	}
	if err != nil {
		return PageMeta{}, err
	}
	if !ok {
		return PageMeta{}, shared.NotFound(KindPage)
	}
	return pg, nil
}

// ---- results ----------------------------------------------------------------

// itemResult is a command's result: the item's row as stored once every
// write step (the revision bump included) ran.
type itemResult struct {
	kind, id string
}

func (r itemResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	p := port(tx)
	if r.kind == KindFolder {
		f, err := liveFolder(ctx, p, r.id)
		if err != nil {
			return nil, err
		}
		tag, err := p.EffectiveTag(ctx, KindFolder, r.id)
		return FolderWritten{Folder: f, EffectiveTag: tag}, err
	}
	return pageWritten(ctx, p, r.id, nil)
}

// FolderWritten is the result of a folder command: the folder's row and its
// effective tag.
type FolderWritten struct {
	Folder
	EffectiveTag Tag `json:"effectiveTag,omitempty"`
}

// PageWritten is the result of a page command: the page's row, its effective
// tag and, after a content write, the items whose link reads (backlinks,
// linked pages) it changed, so clients refresh only those.
type PageWritten struct {
	PageMeta
	EffectiveTag Tag                `json:"effectiveTag,omitempty"`
	LinksChanged []pipeline.ItemRef `json:"linksChanged,omitempty"`
	Warnings     []string           `json:"warnings,omitempty"`
}

// writtenPort reads a written page back.
type writtenPort interface {
	PageLookup
	TagLookup
}

func pageWritten(ctx context.Context, p writtenPort, id string, w *pipeline.ContentWrites) (PageWritten, error) {
	pg, err := livePage(ctx, p, id)
	if err != nil {
		return PageWritten{}, err
	}
	out := PageWritten{PageMeta: pg}
	if w != nil {
		out.LinksChanged = w.Changed(pipeline.DerivedLinks)
	}
	out.EffectiveTag, err = p.EffectiveTag(ctx, KindPage, id)
	return out, err
}

type contentResult struct {
	itemResult
	w        *pipeline.ContentWrites
	warnings []string
}

func (r contentResult) Finalize(ctx context.Context, tx pipeline.Tx) (any, error) {
	pg, err := pageWritten(ctx, port(tx), r.id, r.w)
	pg.Warnings = r.warnings
	return pg, err
}
