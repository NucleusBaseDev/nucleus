// Package links owns the one link table (AD-29, CAP-8): content links
// derived from the inline references in page content and issue
// descriptions, explicit issue→page links made by link commands, and typed
// issue→issue links (blocks, duplicates, relates; FR-43).
//
// Content links are replaced only by ReplaceDerived, which runs inside the
// content write as the pipeline's derived-data step for "page" and "issue"
// items (AD-24): kb and issues hand over the new tree through
// pipeline.ContentSource and never import this package, and this package
// never imports theirs. Explicit links are written only by the commands in
// commands.go. Reads go through Reader, which authorizes with access.
// Storage is reached only through the ports below, implemented in
// store/sqlite. Every reference is by id, so renaming or moving a page or
// issue breaks nothing.
package links

import (
	"context"
	"encoding/json"
	"time"
)

// Command names (AD-18 `/api/v1/cmd/<module>.<Command>`).
const (
	CmdLinkIssuePage   = "links.LinkIssuePage"
	CmdUnlinkIssuePage = "links.UnlinkIssuePage"
	// CmdLinkIssues and CmdUnlinkIssues make and remove typed issue→issue
	// links (FR-43, BEN-44).
	CmdLinkIssues   = "links.LinkIssues"
	CmdUnlinkIssues = "links.UnlinkIssues"
)

// Typed link types, as stored (AD-29): blocks and duplicates in the
// direction given, relates from the lower issue id to the higher.
const (
	TypeBlocks     = "blocks"
	TypeDuplicates = "duplicates"
	TypeRelates    = "relates"
)

// LinkTypes lists the typed link types.
var LinkTypes = []string{TypeBlocks, TypeDuplicates, TypeRelates}

// Seen is how a typed link reads from one of its ends: the source of a
// blocks link "blocks", its target "is blocked by"; relates reads
// "relates to" at both ends.
func Seen(linkType string, fromSource bool) string {
	switch {
	case linkType == TypeRelates:
		return "relates to"
	case fromSource:
		return linkType
	case linkType == TypeBlocks:
		return "is blocked by"
	case linkType == TypeDuplicates:
		return "is duplicated by"
	}
	return linkType
}

// Item kinds a link joins (pipeline.ItemRef.Kind, access.Target.Kind).
const (
	KindPage  = "page"
	KindIssue = "issue"
)

// Origins.
const (
	OriginContent  = "content"
	OriginExplicit = "explicit"
)

// MaxLinks caps the link rows one query reads per direction.
const MaxLinks = 1000

// Link is one row of the link table. A content link names the block of the
// source tree holding the reference; a section link names the target's
// heading block.
type Link struct {
	ID            string `json:"id"`
	Origin        string `json:"origin"`
	SourceKind    string `json:"sourceKind"`
	SourceID      string `json:"sourceId"`
	SourceBlockID string `json:"sourceBlockId,omitempty"`
	TargetKind    string `json:"targetKind"`
	TargetID      string `json:"targetId"`
	TargetBlockID string `json:"targetBlockId,omitempty"`
	// LinkType is a typed issue link's type; "" for every other link.
	LinkType  string    `json:"linkType,omitempty"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
}

// PortLinks is the pipeline.Tx.Port key of Port.
const PortLinks = "links.file"

// Port is the links module's storage on one org file, bound to one write
// transaction.
type Port interface {
	// ContentLinks lists the content links of one source item.
	ContentLinks(ctx context.Context, sourceKind, sourceID string) ([]Link, error)
	// DeleteLinks removes links by id.
	DeleteLinks(ctx context.Context, ids []string) error
	// PageContent reads a page's stored tree, trashed rows included.
	PageContent(ctx context.Context, pageID string) (json.RawMessage, bool, error)
	// InsertLink stores one link. A duplicate of the unique key is
	// `conflict` link_taken; a used id is `conflict` id_taken.
	InsertLink(ctx context.Context, l Link) error
	// ItemExists reports whether a page or issue with the id has a row in
	// this org file, trashed rows included (links to trashed items are kept
	// and hidden on read, AD-29).
	ItemExists(ctx context.Context, kind, id string) (bool, error)
	// ItemLive reports whether the page (its workspace live and its KB
	// enabled) or issue (its project and workspace live) is not trashed.
	ItemLive(ctx context.Context, kind, id string) (bool, error)
	// Explicit reads the explicit link of an issue to a page.
	Explicit(ctx context.Context, issueID, pageID string) (Link, bool, error)
	// LinkByID reads any link by id.
	LinkByID(ctx context.Context, id string) (Link, bool, error)
	// DeleteExplicit removes the explicit link of an issue to a page and
	// returns it.
	DeleteExplicit(ctx context.Context, issueID, pageID string) (Link, bool, error)
	// TypedLink reads the typed link of the type from source to target.
	TypedLink(ctx context.Context, sourceID, targetID, linkType string) (Link, bool, error)
}

// PageSummary is a page as link lists and the title index show it. Path is
// the workspace name and the folders from Home (Home excluded), joined by
// " / ".
type PageSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	WorkspaceID string `json:"workspaceId"`
	FolderID    string `json:"folderId"`
}

// StatusSummary is an issue's status.
type StatusSummary struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
}

// IssueSummary is an issue as link lists show it.
type IssueSummary struct {
	ID          string        `json:"id"`
	Key         string        `json:"key"`
	Title       string        `json:"title"`
	ProjectID   string        `json:"projectId"`
	ProjectName string        `json:"projectName"`
	Status      StatusSummary `json:"status"`
}

// ProjectSummary is a project of the title index.
type ProjectSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	KeyPrefix   string `json:"keyPrefix"`
	WorkspaceID string `json:"workspaceId"`
}

// Grouped is one far end of an item's links, grouped in the store: every
// link between the item and Kind/ID (and, for outgoing links, BlockID, the
// target heading) folded into one, with the earliest date, which origins
// join them, and the explicit link's id.
type Grouped struct {
	Kind     string
	ID       string
	BlockID  string
	LinkedAt time.Time
	Content  bool
	Explicit bool
	LinkID   string
}

// Store is the read side, implemented by store/sqlite. It does no access
// filtering: Reader does. An org file that does not exist reads as empty.
// Summaries and groups list only live items (not trashed, under live
// containers, pages only in an enabled KB).
type Store interface {
	// OrgExists reports whether the org file exists and holds the org.
	OrgExists(ctx context.Context, orgID string) (bool, error)
	// Incoming groups the links whose target is the item by live source
	// (the item itself excluded), newest first, at most limit.
	Incoming(ctx context.Context, orgID, kind, id string, limit int) ([]Grouped, error)
	// Outgoing groups the links whose source is the item by live target
	// and heading, newest first, at most limit.
	Outgoing(ctx context.Context, orgID, kind, id string, limit int) ([]Grouped, error)
	// IssuePageGroups groups all references to the same page before paging.
	// The key is (earliest link time, page ID), both descending.
	IssuePageGroups(ctx context.Context, orgID, issueID string, incoming bool, before time.Time, beforeID string, limit int) ([]Grouped, string, error)
	// IndexedIssuePageGroups uses a transactionally maintained ordered index.
	IndexedIssuePageGroups(ctx context.Context, orgID, issueID string, incoming bool, before time.Time, beforeID string, limit int) ([]Grouped, string, error)
	// Pages returns the live pages among ids (nil ids: every live page).
	Pages(ctx context.Context, orgID string, ids []string) ([]PageSummary, error)
	// Issues returns the live issues among ids (nil ids: every live issue).
	Issues(ctx context.Context, orgID string, ids []string) ([]IssueSummary, error)
	// Projects lists the live projects.
	Projects(ctx context.Context, orgID string) ([]ProjectSummary, error)
	// TypedLinks lists the typed links with the issue at either end whose
	// other end is live, oldest first, at most limit.
	TypedLinks(ctx context.Context, orgID, issueID string, limit int) ([]Link, error)
}
