package kb

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

// Reader is the kb module's query interface for adapters. Every read is
// authorized with access (AD-4); a target the actor cannot read, a missing
// one and a disabled KB all read as not found.
type Reader struct {
	store Store
}

// NewReader returns a Reader over s.
func NewReader(s Store) *Reader { return &Reader{store: s} }

// Tree is a workspace's KB tree: every folder and the metadata of every
// page, without content.
type Tree struct {
	WorkspaceID  string     `json:"workspaceId"`
	HomeFolderID string     `json:"homeFolderId"`
	Folders      []Folder   `json:"folders"`
	Pages        []PageMeta `json:"pages"`
}

// Tree returns the workspace's tree; false when it is not readable.
func (r *Reader) Tree(ctx context.Context, a access.Actor, orgID, workspaceID string) (Tree, bool, error) {
	if !isUUIDv7(orgID) || !isUUIDv7(workspaceID) ||
		!access.CanRead(a, access.Target{Kind: "workspace", ID: workspaceID, OrgID: orgID}) {
		return Tree{}, false, nil
	}
	enabled, home, found, err := r.store.Workspace(ctx, orgID, workspaceID)
	if err != nil || !found || !enabled || home == "" {
		return Tree{}, false, err
	}
	folders, pages, err := r.store.Tree(ctx, orgID, workspaceID)
	if err != nil {
		return Tree{}, false, err
	}
	if folders == nil {
		folders = []Folder{}
	}
	if pages == nil {
		pages = []PageMeta{}
	}
	return Tree{WorkspaceID: workspaceID, HomeFolderID: home, Folders: folders, Pages: pages}, true, nil
}

// Page returns one page with its content and both counters; false when it
// is not readable.
func (r *Reader) Page(ctx context.Context, a access.Actor, orgID, pageID string) (Page, bool, error) {
	if !isUUIDv7(orgID) || !isUUIDv7(pageID) ||
		!access.CanRead(a, access.Target{Kind: KindPage, ID: pageID, OrgID: orgID}) {
		return Page{}, false, nil
	}
	p, enabled, found, err := r.store.Page(ctx, orgID, pageID)
	if err != nil || !found || !enabled {
		return Page{}, false, err
	}
	return p, true, nil
}
