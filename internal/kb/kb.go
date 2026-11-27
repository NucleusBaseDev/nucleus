// Package kb owns a workspace's knowledge base: folders rooted at Home and
// the pages they hold (CAP-7, CAP-16).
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
)

// Item kinds (pipeline.ItemRef.Kind, access.Target.Kind).
const (
	KindFolder = "folder"
	KindPage   = "page"
)

// MaxNameLen is the longest folder or page name, in characters.
const MaxNameLen = 200

// Folder is a KB folder. Home is the root: no parent.
type Folder struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspaceId"`
	KBID        string    `json:"-"`
	ParentID    *string   `json:"parentId"`
	Name        string    `json:"name"`
	IsHome      bool      `json:"isHome"`
	Revision    int64     `json:"revision"`
	CreatedBy   string    `json:"createdBy"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// PageMeta is a page without its content.
type PageMeta struct {
	ID              string    `json:"id"`
	WorkspaceID     string    `json:"workspaceId"`
	FolderID        string    `json:"folderId"`
	Name            string    `json:"name"`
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
	// Bump increments revision (and content_revision when content is true)
	// and sets updated_at.
	Bump(ctx context.Context, kind, id string, content bool, at time.Time) error
}

// Store is the read side, implemented by store/sqlite. It does no access
// filtering: Reader does. An org file that does not exist reads as not
// found.
type Store interface {
	// Workspace reports whether the workspace exists (not trashed) and
	// whether its KB is enabled, with the KB's Home folder id.
	Workspace(ctx context.Context, orgID, workspaceID string) (kbEnabled bool, homeID string, found bool, err error)
	// Tree lists the workspace's folders and page metadata.
	Tree(ctx context.Context, orgID, workspaceID string) ([]Folder, []PageMeta, error)
	// Page reads one page with its content, and whether its workspace's KB
	// is enabled.
	Page(ctx context.Context, orgID, pageID string) (Page, bool, bool, error)
}
