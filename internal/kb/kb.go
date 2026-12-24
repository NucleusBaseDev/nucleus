// Package kb owns a workspace's knowledge base: folders rooted at Home and
// the pages they hold (CAP-7, CAP-16), a folder's purpose (FR-35) and the AI
// and Non-AI tags with the Non-AI guard (CAP-9).
//
// Every write is a command registered in init and run by pipeline.Dispatch;
// revision bumps and the strict content check run as the pipeline's
// revision steps for the "folder" and "page" kinds (AD-10). Storage is
// reached only through the ports below, implemented in store/sqlite. Reads
// go through Reader, which authorizes with access. The module never imports
// org: the workspace and its KB are read through these ports.
package kb

import (
	"context"
	"encoding/json"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Command names (AD-18 `/api/v1/cmd/<module>.<Command>`).
const (
	CmdCreateFolder      = "kb.CreateFolder"
	CmdRenameFolder      = "kb.RenameFolder"
	CmdMoveFolder        = "kb.MoveFolder"
	CmdCreatePage        = "kb.CreatePage"
	CmdRenamePage        = "kb.RenamePage"
	CmdMovePage          = "kb.MovePage"
	CmdUpdatePageContent = "kb.UpdatePageContent"
	CmdLinkPage          = "kb.LinkPage"
	CmdUpdatePageSection = "kb.UpdatePageSection"
	CmdSetFolderPurpose  = "kb.SetFolderPurpose"
	CmdSetPageTemplate   = "kb.SetPageTemplate"
	// CmdSetAITag is the agents' tag command (AD-14); the other three are for
	// signed-in users only.
	CmdSetAITag     = "kb.SetAITag"
	CmdSetUserAITag = "kb.SetUserAITag"
	CmdSetNonAITag  = "kb.SetNonAITag"
	CmdRemoveTag    = "kb.RemoveTag"
)

// Item kinds (pipeline.ItemRef.Kind, access.Target.Kind).
const (
	KindFolder = "folder"
	KindPage   = "page"
)

// MaxNameLen is the longest folder or page name, in characters.
const MaxNameLen = 50

// MaxPurposeLen is the longest folder purpose, in characters.
const MaxPurposeLen = 500

// MaxLinkTextLen is the longest link text of kb.LinkPage, in characters.
const MaxLinkTextLen = 500

// Tag is the AI or Non-AI tag of a folder or page, or none. A folder's tag
// applies to everything beneath it, and the nearest tag up the folder chain
// wins: that is the item's effective tag.
type Tag string

const (
	TagNone  Tag = ""
	TagAI    Tag = "ai"
	TagNonAI Tag = "non_ai"
)

// Section is a page section (AD-31).
type Section = doc.Section

// Folder is a KB folder. Home is the root: no parent.
type Folder struct {
	ID          string  `json:"id"`
	WorkspaceID string  `json:"workspaceId"`
	KBID        string  `json:"-"`
	ParentID    *string `json:"parentId"`
	Name        string  `json:"name"`
	IsHome      bool    `json:"isHome"`
	// Purpose says what the folder holds; "" for none.
	Purpose string `json:"purpose"`
	// Tag is the folder's own tag, not the effective one.
	Tag       Tag       `json:"tag"`
	Revision  int64     `json:"revision"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// PageMeta is a page without its content.
type PageMeta struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	FolderID    string `json:"folderId"`
	Name        string `json:"name"`
	// Tag is the page's own tag, not the effective one.
	Tag Tag `json:"tag"`
	// IsTemplate: the page is offered as a template for new pages (FR-36).
	IsTemplate      bool      `json:"isTemplate"`
	Revision        int64     `json:"revision"`
	ContentRevision int64     `json:"contentRevision"`
	CreatedBy       string    `json:"createdBy"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// Page is a page with its content: a canonical internal/doc tree.
type Page struct {
	PageMeta
	Content json.RawMessage `json:"content"`
}

// PortKB is the pipeline.Tx.Port key of Port.
const PortKB = "kb.file"

// Port is the kb module's storage on one org file, bound to one write
// transaction. Every read skips trashed rows.
type Port interface {
	Folder(ctx context.Context, id string) (Folder, bool, error)
	PageMeta(ctx context.Context, id string) (PageMeta, bool, error)
	// PageContent returns the page's tree and content_revision.
	PageContent(ctx context.Context, id string) (json.RawMessage, int64, bool, error)
	// KBEnabled reports whether the workspace exists, is not trashed and has
	// its KB enabled.
	KBEnabled(ctx context.Context, workspaceID string) (bool, error)
	// IDUsed reports whether any folder or page row, trashed ones included,
	// has the id.
	IDUsed(ctx context.Context, id string) (bool, error)
	// FolderAncestors lists the folder and its ancestors (nearest first) in
	// one query, and whether the chain ends at Home.
	FolderAncestors(ctx context.Context, id string) (chain []string, reachesHome bool, err error)
	// FolderNameTaken reports whether another folder under parentID has the
	// folded name.
	FolderNameTaken(ctx context.Context, parentID, fold, exceptID string) (bool, error)
	// PageNameTaken reports whether another page in folderID has the folded
	// name.
	PageNameTaken(ctx context.Context, folderID, fold, exceptID string) (bool, error)
	// InsertFolder and InsertPage store revision 0 (and content_revision 0):
	// the pipeline's bump makes the first stored revision 1. A sibling name
	// clash on the unique indexes is `conflict` name_taken.
	InsertFolder(ctx context.Context, f Folder, fold string) error
	InsertPage(ctx context.Context, p PageMeta, fold string, content json.RawMessage) error
	SetFolderName(ctx context.Context, id, name, fold string) error
	SetFolderParent(ctx context.Context, id, parentID string) error
	SetPageName(ctx context.Context, id, name, fold string) error
	SetPageFolder(ctx context.Context, id, folderID string) error
	SetPageContent(ctx context.Context, id string, content json.RawMessage) error
	SetFolderPurpose(ctx context.Context, id, purpose string) error
	// SetPageTemplate marks the page as a template or not.
	SetPageTemplate(ctx context.Context, id string, on bool) error
	// SetTag sets the folder's or page's own tag (TagNone clears it).
	SetTag(ctx context.Context, kind, id string, tag Tag) error
	// EffectiveTag is the nearest tag of the folder or page and its folder
	// chain; TagNone when there is none, or no such item.
	EffectiveTag(ctx context.Context, kind, id string) (Tag, error)
	// HasNonAIBelow reports whether any folder or page inside the folder,
	// at any depth, is tagged Non-AI.
	HasNonAIBelow(ctx context.Context, folderID string) (bool, error)
	// TrashedNonAI reports whether a trashed folder or page, anything in its
	// trash unit, or any folder above it (trashed or not) is tagged Non-AI;
	// false when no such item is in the trash.
	TrashedNonAI(ctx context.Context, kind, id string) (bool, error)
	// OthersBelow counts the live folders and pages inside the folder, at
	// any depth, that someone other than userID created.
	OthersBelow(ctx context.Context, folderID, userID string) (int, error)
	// IssueIDByKey finds the live issue with the PREFIX-N key.
	IssueIDByKey(ctx context.Context, key string) (string, bool, error)
	// PageIDByPath finds the live page at a slash-separated path of names:
	// from the workspace's Home, or starting with a workspace's name.
	PageIDByPath(ctx context.Context, workspaceID, path string) (string, bool, error)
	// SectionPageContent reads a live page, its workspace live with the KB
	// enabled, for a section link by heading.
	SectionPageContent(ctx context.Context, pageID string) (json.RawMessage, bool, error)
	// RefPort reads uploaded files and what refers to them, for the
	// write-time file reference check and Markdown attachments (AD-20).
	files.RefPort
	// Bump increments revision (and content_revision when content is true)
	// and sets updated_at.
	Bump(ctx context.Context, kind, id string, content bool, at time.Time) error
	// StampTrash sets trash_unit_id on the live page, or on the live folder
	// and every live folder and page inside it, and lists them (the root
	// first).
	StampTrash(ctx context.Context, kind, id, unitID string) ([]pipeline.ItemRef, error)
}

// Store is the read side, implemented by store/sqlite. It does no access
// filtering: Reader does. An org file that does not exist reads as not
// found.
type Store interface {
	// Trashed reports whether the page or folder exists and is in the trash.
	Trashed(ctx context.Context, orgID, kind, id string) (bool, error)
	// Workspace reports whether the workspace exists (not trashed) and
	// whether its KB is enabled, with the KB's Home folder id.
	Workspace(ctx context.Context, orgID, workspaceID string) (kbEnabled bool, homeID string, found bool, err error)
	// Tree lists the workspace's folders and page metadata.
	Tree(ctx context.Context, orgID, workspaceID string) ([]Folder, []PageMeta, error)
	// Page reads one page with its content, and whether its workspace's KB
	// is enabled.
	Page(ctx context.Context, orgID, pageID string) (Page, bool, bool, error)
	// Folder reads one folder, and whether its workspace's KB is enabled.
	Folder(ctx context.Context, orgID, folderID string) (Folder, bool, bool, error)
	// EffectiveTag is Port.EffectiveTag on a read snapshot.
	EffectiveTag(ctx context.Context, orgID, kind, id string) (Tag, error)
	// ChildFolders lists the folder's folders by name ignoring case, after
	// the folder `after` ("" for the start), at most limit.
	ChildFolders(ctx context.Context, orgID, folderID, after string, limit int) ([]Folder, error)
	// ChildPages lists the folder's pages in the same way, with their content
	// only when withContent is true.
	ChildPages(ctx context.Context, orgID, folderID, after string, limit int, withContent bool) ([]Page, error)
}
