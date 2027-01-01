// Package kb owns a workspace's knowledge base: folders rooted at Home and
// the pages they hold (CAP-7, CAP-16), a folder's purpose (FR-35) and the AI
// and Non-AI tags with the Non-AI guard (CAP-9).
//
// Every write is a command registered in init and run by pipeline.Dispatch;
// revision bumps and the strict content check run as the pipeline's
// revision steps for the "folder" and "page" kinds (AD-10). Storage is
// reached only through the ports beside each topic, implemented in store/sqlite. Reads
// go through Reader, which authorizes with access. The module never imports
// org: the workspace and its KB are read through these ports.
package kb

import (
	"context"
	"encoding/json"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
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
	CmdSetChoicesDone    = "kb.SetChoicesDone"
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
	// ChoicesDone says who finished choosing in the page's choice lists, nil
	// for nobody.
	ChoicesDone *pipeline.ChoicesDone `json:"choicesDone"`
}

// AINote is what the activity knows about an AI-tagged page. A fact it can't
// tell is left out.
type AINote struct {
	// TaggedBy is who set the tag, on the page or on the folder it comes from,
	// as the activity names them: "User", or "User (Client)" for an agent.
	TaggedBy string `json:"taggedBy,omitempty"`
	// LastEditAt is when an agent last wrote the page's content.
	LastEditAt *time.Time `json:"lastEditAt,omitempty"`
}

// PageView is a page as its screen reads it.
type PageView struct {
	Page
	// AI is there only when the page's effective tag is AI.
	AI *AINote `json:"ai,omitempty"`
}

// PortKB is the pipeline.Tx.Port key of Port.
const PortKB = "kb.file"

// Port is the kb module's storage on one org file, bound to one write
// transaction. Every read skips trashed rows unless it says otherwise.
//
// It only joins the interfaces of the topics, each defined beside its
// commands. Helpers take the one they need. A new topic doesn't extend Port:
// it defines its own interface and gets it from the transaction by PortKB.
type Port interface {
	FolderPort
	PagePort
	ContentPort
	MarkdownPort
	PurposePort
	TemplatePort
	TagPort
	GuardPort
	TrashPort
	RevisionPort
}

// Store is the read side, implemented by store/sqlite. It does no access
// filtering: Reader does. An org file that does not exist reads as not
// found.
type Store interface {
	// Trashed is the page's or folder's workspace and the trash unit that holds
	// it. The unit is "" when it isn't in the trash, or doesn't exist.
	Trashed(ctx context.Context, orgID, kind, id string) (workspaceID, unitID string, err error)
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
	// EffectiveTag is TagLookup.EffectiveTag on a read snapshot.
	EffectiveTag(ctx context.Context, orgID, kind, id string) (Tag, error)
	// AINote is what is known about the page's AI tag, nil when its effective
	// tag isn't AI.
	AINote(ctx context.Context, orgID, pageID string) (*AINote, error)
	// ChildFolders lists the folder's folders in the order of CompareNames, after
	// the folder `after` ("" for the start), at most limit.
	ChildFolders(ctx context.Context, orgID, folderID, after string, limit int) ([]Folder, error)
	// ChildPages lists the folder's pages in the same way, with their content
	// only when withContent is true.
	ChildPages(ctx context.Context, orgID, folderID, after string, limit int, withContent bool) ([]Page, error)
}
