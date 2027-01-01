package kb

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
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

// home returns the workspace's Home folder id; false when its KB is not
// readable.
func (r *Reader) home(ctx context.Context, a access.Actor, orgID, workspaceID string) (string, bool, error) {
	if !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(workspaceID) {
		return "", false, nil
	}
	enabled, home, found, err := r.store.Workspace(ctx, orgID, workspaceID)
	if err != nil || !found || !enabled || home == "" {
		return "", false, err
	}
	// Authorized on Home, so a grant on the KB alone reads it (FR-10).
	if !access.CanRead(a, access.Target{Kind: KindFolder, ID: home, OrgID: orgID}) {
		return "", false, nil
	}
	return home, true, nil
}

// HomeFolder is the id of the workspace's Home folder; false when its KB is
// not readable.
func (r *Reader) HomeFolder(ctx context.Context, a access.Actor, orgID, workspaceID string) (string, bool, error) {
	return r.home(ctx, a, orgID, workspaceID)
}

// Tree returns the workspace's tree; false when it is not readable.
func (r *Reader) Tree(ctx context.Context, a access.Actor, orgID, workspaceID string) (Tree, bool, error) {
	home, ok, err := r.home(ctx, a, orgID, workspaceID)
	if err != nil || !ok {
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
	if !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(pageID) ||
		!access.CanRead(a, access.Target{Kind: KindPage, ID: pageID, OrgID: orgID}) {
		return Page{}, false, nil
	}
	p, enabled, found, err := r.store.Page(ctx, orgID, pageID)
	if err == nil && !found {
		err = r.trashed(ctx, orgID, KindPage, pageID)
	}
	if err != nil || !found || !enabled {
		return Page{}, false, err
	}
	if err := shared.CheckChoices(ctx, p.ChoicesDone, p.Content); err != nil {
		return Page{}, false, err
	}
	return p, true, nil
}

// PageView is Page with what its AI banner says. The facts come from the
// activity of the page and of the folders above it: whoever reads the page may
// read those too, as grants stop at the KB (FR-10).
func (r *Reader) PageView(ctx context.Context, a access.Actor, orgID, pageID string) (PageView, bool, error) {
	p, ok, err := r.Page(ctx, a, orgID, pageID)
	if err != nil || !ok {
		return PageView{}, false, err
	}
	note, err := r.store.AINote(ctx, orgID, pageID)
	return PageView{Page: p, AI: note}, err == nil, err
}

// ---- reads for agents -------------------------------------------------------

// Page sizes of the folder queries (Conventions: Pagination).
const (
	DefaultPageSize = 100
	MaxPageSize     = 500
)

func pageSize(limit int) int {
	if limit <= 0 {
		return DefaultPageSize
	}
	return min(limit, MaxPageSize)
}

// FolderInfo is a folder with its effective tag.
type FolderInfo struct {
	Folder
	EffectiveTag Tag
}

// PageInfo is a page with its effective tag.
type PageInfo struct {
	PageMeta
	EffectiveTag Tag
}

// PageText is a page as canonical Markdown with its section index.
type PageText struct {
	PageInfo
	Markdown string
	Sections []Section
	// ChoicesDone is the page's mark; a read of a whole folder leaves it out.
	ChoicesDone *pipeline.ChoicesDone
}

// SectionText is one section of a page: the canonical Markdown of its blocks,
// and the content_revision it was read at.
type SectionText struct {
	PageID          string
	ContentRevision int64
	Section         Section
	Markdown        string
}

// ChildRef names one child of a folder: where a listing resumes. The zero
// value is the start.
type ChildRef struct {
	Kind string
	ID   string
}

// Listing is one page of a folder's children: folders first, then pages, each
// in the order of CompareNames. More says children follow.
type Listing struct {
	Folder  FolderInfo
	Folders []FolderInfo
	Pages   []PageInfo
	More    bool
}

func badCursor() error {
	return shared.Invalid("cursor", "cursor is not one this list returned, or what it points at is gone")
}

// folder reads a readable folder with its effective tag.
func (r *Reader) folder(ctx context.Context, a access.Actor, orgID, folderID string) (FolderInfo, bool, error) {
	if !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(folderID) ||
		!access.CanRead(a, access.Target{Kind: KindFolder, ID: folderID, OrgID: orgID}) {
		return FolderInfo{}, false, nil
	}
	f, enabled, found, err := r.store.Folder(ctx, orgID, folderID)
	if err == nil && !found {
		err = r.trashed(ctx, orgID, KindFolder, folderID)
	}
	if err != nil || !found || !enabled {
		return FolderInfo{}, false, err
	}
	tag, err := r.store.EffectiveTag(ctx, orgID, KindFolder, folderID)
	return FolderInfo{Folder: f, EffectiveTag: tag}, err == nil, err
}

// trashed is `trashed` when the readable item is in the trash (AD-28: a
// direct read of a trashed item says so), else nil.
func (r *Reader) trashed(ctx context.Context, orgID, kind, id string) error {
	wsID, unitID, err := r.store.Trashed(ctx, orgID, kind, id)
	if err != nil || unitID == "" {
		return err
	}
	return shared.Trashed(kind, wsID, unitID)
}

// inherit is a child's effective tag: its own, else its folder's.
func inherit(own, folder Tag) Tag {
	if own != TagNone {
		return own
	}
	return folder
}

// checkAfter refuses a cursor naming something that is no longer a child of
// the folder.
func (r *Reader) checkAfter(ctx context.Context, orgID, folderID string, after ChildRef) error {
	if after == (ChildRef{}) {
		return nil
	}
	if !shared.IsUUIDv7(after.ID) {
		return badCursor()
	}
	switch after.Kind {
	case KindFolder:
		f, _, found, err := r.store.Folder(ctx, orgID, after.ID)
		if err != nil {
			return err
		}
		if !found || f.ParentID == nil || *f.ParentID != folderID {
			return badCursor()
		}
	case KindPage:
		p, _, found, err := r.store.Page(ctx, orgID, after.ID)
		if err != nil {
			return err
		}
		if !found || p.FolderID != folderID {
			return badCursor()
		}
	default:
		return badCursor()
	}
	return nil
}

// ListFolder lists at most limit children of a folder, after `after`; false
// when the folder is not readable. A stale `after` is `validation`.
func (r *Reader) ListFolder(ctx context.Context, a access.Actor, orgID, folderID string, after ChildRef, limit int) (Listing, bool, error) {
	f, ok, err := r.folder(ctx, a, orgID, folderID)
	if err != nil || !ok {
		return Listing{}, false, err
	}
	if err := r.checkAfter(ctx, orgID, folderID, after); err != nil {
		return Listing{}, false, err
	}
	n := pageSize(limit)
	out := Listing{Folder: f, Folders: []FolderInfo{}, Pages: []PageInfo{}}
	read := 0
	if after.Kind != KindPage {
		folders, err := r.store.ChildFolders(ctx, orgID, folderID, after.ID, n+1)
		if err != nil {
			return Listing{}, false, err
		}
		if len(folders) > n {
			folders, out.More = folders[:n], true
		}
		read = len(folders)
		// Grants stop at the KB (no folder or page grants, FR-10), so a
		// readable folder's children are readable too.
		for _, c := range folders {
			out.Folders = append(out.Folders, FolderInfo{Folder: c, EffectiveTag: inherit(c.Tag, f.EffectiveTag)})
		}
	}
	if out.More {
		return out, true, nil
	}
	afterPage := ""
	if after.Kind == KindPage {
		afterPage = after.ID
	}
	left := n - read
	pages, err := r.store.ChildPages(ctx, orgID, folderID, afterPage, left+1, false)
	if err != nil {
		return Listing{}, false, err
	}
	if len(pages) > left {
		pages, out.More = pages[:left], true
	}
	for _, c := range pages {
		out.Pages = append(out.Pages, PageInfo{PageMeta: c.PageMeta, EffectiveTag: inherit(c.Tag, f.EffectiveTag)})
	}
	return out, true, nil
}

// pageText renders a page's stored tree.
func pageText(ctx context.Context, p Page, tag Tag) (PageText, error) {
	release, err := doc.AcquireValidation(ctx, len(p.Content))
	if err != nil {
		return PageText{}, err
	}
	defer release()
	d, err := doc.ParseJSON(p.Content)
	if err != nil {
		return PageText{}, err
	}
	return PageText{
		PageInfo:    PageInfo{PageMeta: p.PageMeta, EffectiveTag: tag},
		Markdown:    doc.ToMarkdown(d),
		Sections:    doc.Sections(d),
		ChoicesDone: p.ChoicesDone,
	}, nil
}

// FolderText is some of a folder's own pages as Markdown, in the order of
// CompareNames. More says pages follow.
type FolderText struct {
	Folder FolderInfo
	Pages  []PageText
	More   bool
}

// FolderPages reads at most limit pages of a folder after the page `after`
// ("" for the start); false when the folder is not readable.
func (r *Reader) FolderPages(ctx context.Context, a access.Actor, orgID, folderID, after string, limit int) (FolderText, bool, error) {
	f, ok, err := r.folder(ctx, a, orgID, folderID)
	if err != nil || !ok {
		return FolderText{}, false, err
	}
	if after != "" {
		if err := r.checkAfter(ctx, orgID, folderID, ChildRef{Kind: KindPage, ID: after}); err != nil {
			return FolderText{}, false, err
		}
	}
	n := pageSize(limit)
	pages, err := r.store.ChildPages(ctx, orgID, folderID, after, n+1, false)
	if err != nil {
		return FolderText{}, false, err
	}
	out := FolderText{Folder: f, Pages: []PageText{}}
	if len(pages) > n {
		pages, out.More = pages[:n], true
	}
	// A readable folder's pages are readable (grants stop at the KB).
	for _, meta := range pages {
		// Keep the lookahead metadata-only and release each raw tree
		// before fetching the next one. The page may have moved between reads.
		p, enabled, found, err := r.store.Page(ctx, orgID, meta.ID)
		if err != nil || !found || !enabled || p.FolderID != folderID {
			return FolderText{}, false, err
		}
		t, err := pageText(ctx, p, inherit(p.Tag, f.EffectiveTag))
		if err != nil {
			return FolderText{}, false, err
		}
		out.Pages = append(out.Pages, t)
	}
	return out, true, nil
}

// PageMarkdown reads one page as Markdown with its section index; false when
// it is not readable.
func (r *Reader) PageMarkdown(ctx context.Context, a access.Actor, orgID, pageID string) (PageText, bool, error) {
	p, ok, err := r.Page(ctx, a, orgID, pageID)
	if err != nil || !ok {
		return PageText{}, false, err
	}
	tag, err := r.store.EffectiveTag(ctx, orgID, KindPage, pageID)
	if err != nil {
		return PageText{}, false, err
	}
	t, err := pageText(ctx, p, tag)
	return t, err == nil, err
}

// Section reads the section of a page that ref names (AD-31: a heading's
// block id, text or path); false when the page is not readable. No match or
// more than one is `validation` listing candidates.
func (r *Reader) Section(ctx context.Context, a access.Actor, orgID, pageID, ref string) (SectionText, bool, error) {
	p, ok, err := r.Page(ctx, a, orgID, pageID)
	if err != nil || !ok {
		return SectionText{}, false, err
	}
	release, err := doc.AcquireValidation(ctx, len(p.Content))
	if err != nil {
		return SectionText{}, false, err
	}
	defer release()
	d, err := doc.ParseJSON(p.Content)
	if err != nil {
		return SectionText{}, false, err
	}
	s, blocks, err := doc.ResolveSection(d, ref)
	if err != nil {
		return SectionText{}, false, sectionError(err)
	}
	return SectionText{
		PageID: p.ID, ContentRevision: p.ContentRevision, Section: s,
		Markdown: doc.ToMarkdown(&doc.Doc{SchemaVersion: doc.SchemaVersion, Content: blocks}),
	}, true, nil
}

// PageTags returns the effective tag of each readable page among ids.
func (r *Reader) PageTags(ctx context.Context, a access.Actor, orgID string, ids []string) (map[string]Tag, error) {
	out := map[string]Tag{}
	for _, id := range ids {
		if !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(id) || !access.CanRead(a, access.Target{Kind: KindPage, ID: id, OrgID: orgID}) {
			continue
		}
		tag, err := r.store.EffectiveTag(ctx, orgID, KindPage, id)
		if err != nil {
			return nil, err
		}
		out[id] = tag
	}
	return out, nil
}
