package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Folders: listing them and reading their pages, and changing them.

type folderListing struct {
	Folder     folderEntry   `json:"folder"`
	Folders    []folderEntry `json:"folders"`
	Pages      []pageEntry   `json:"pages"`
	NextCursor string        `json:"nextCursor,omitempty"`
}

type folderPage struct {
	pageEntry
	Markdown string `json:"markdown"`
}

type folderRead struct {
	Folder     folderEntry  `json:"folder"`
	Pages      []folderPage `json:"pages"`
	NextCursor string       `json:"nextCursor,omitempty"`
}

// folderArgs names a folder: by its id, or as a workspace's Home.
type folderArgs struct {
	OrgID       string `json:"orgId"`
	WorkspaceID string `json:"workspaceId"`
	FolderID    string `json:"folderId"`
	Cursor      string `json:"cursor"`
}

// folderCursor is where the next page of a folder starts: in Folder, after
// the child After of kind Kind.
type folderCursor struct {
	Folder string `json:"f"`
	Kind   string `json:"k"`
	After  string `json:"a"`
}

// target resolves the folder the arguments name and where to resume in it.
func (a *adapter) target(ctx context.Context, c call, in folderArgs) (string, kb.ChildRef, error) {
	var after kb.ChildRef
	if (in.FolderID == "") == (in.WorkspaceID == "") {
		return "", after, badArguments("give folderId, or workspaceId for its Home folder")
	}
	id := in.FolderID
	if id == "" {
		home, ok, err := a.kb.HomeFolder(ctx, c.token.Actor(c.client, c.agent), in.OrgID, in.WorkspaceID)
		if err != nil {
			return "", after, err
		}
		if !ok {
			return "", after, shared.NotFound("knowledge base")
		}
		id = home
	}
	if in.Cursor != "" {
		var cur folderCursor
		if err := readCursor(in.Cursor, &cur); err != nil {
			return "", after, err
		}
		if cur.Folder != id || cur.After == "" {
			return "", after, staleCursor()
		}
		after = kb.ChildRef{Kind: cur.Kind, ID: cur.After}
	}
	return id, after, nil
}

// folderBatch and readBatch are how many children and pages are read at a
// time.
const (
	folderBatch = 100
	readBatch   = 20
)

func (a *adapter) listFolder(ctx context.Context, c call, in folderArgs) (any, error) {
	id, after, err := a.target(ctx, c, in)
	if err != nil {
		return nil, err
	}
	out := folderListing{Folders: []folderEntry{}, Pages: []pageEntry{}}
	page := budget{limit: listBudget}
	for {
		l, ok, err := a.kb.ListFolder(ctx, c.token.Actor(c.client, c.agent), in.OrgID, id, after, folderBatch)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, shared.NotFound(kb.KindFolder)
		}
		out.Folder = newFolderEntry(l.Folder.Folder, l.Folder.EffectiveTag)
		next := func() any {
			out.NextCursor = encodeCursor(folderCursor{Folder: id, Kind: after.Kind, After: after.ID})
			return out
		}
		for _, f := range l.Folders {
			e := newFolderEntry(f.Folder, f.EffectiveTag)
			// The parent is the listed folder, said once.
			e.ParentID = nil
			if !page.take(e) {
				return next(), nil
			}
			out.Folders = append(out.Folders, e)
			after = kb.ChildRef{Kind: kb.KindFolder, ID: f.ID}
		}
		for _, p := range l.Pages {
			e := newPageEntry(p.PageMeta, p.EffectiveTag)
			if !page.take(e) {
				return next(), nil
			}
			out.Pages = append(out.Pages, e)
			after = kb.ChildRef{Kind: kb.KindPage, ID: p.ID}
		}
		if !l.More || len(l.Folders)+len(l.Pages) == 0 {
			return out, nil
		}
	}
}

func (a *adapter) readFolder(ctx context.Context, c call, in folderArgs) (any, error) {
	id, after, err := a.target(ctx, c, in)
	if err != nil {
		return nil, err
	}
	if after.ID != "" && after.Kind != kb.KindPage {
		return nil, staleCursor()
	}
	out := folderRead{Pages: []folderPage{}}
	page := budget{limit: folderReadBudget}
	last := after.ID
	for {
		l, ok, err := a.kb.FolderPages(ctx, c.token.Actor(c.client, c.agent), in.OrgID, id, last, readBatch)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, shared.NotFound(kb.KindFolder)
		}
		out.Folder = newFolderEntry(l.Folder.Folder, l.Folder.EffectiveTag)
		for _, p := range l.Pages {
			e := folderPage{pageEntry: newPageEntry(p.PageMeta, p.EffectiveTag), Markdown: p.Markdown}
			if !page.take(e) {
				out.NextCursor = encodeCursor(folderCursor{Folder: id, Kind: kb.KindPage, After: last})
				return out, nil
			}
			out.Pages = append(out.Pages, e)
			last = p.ID
		}
		if !l.More || len(l.Pages) == 0 {
			return out, nil
		}
	}
}

// folderParams are the arguments that name a folder to list or read.
var folderParams = []param{orgIDParam, text("folderId", "folder id (or give workspaceId)"),
	text("workspaceId", "workspace id, for its Home folder (instead of folderId)"), cursorParam}

func (a *adapter) addKBListFolderTool(s *sdk.Server) {
	add(s, "kb_list_folder", "List a folder", "List a knowledge-base folder: its folders (with purpose and effective tag) "+
		"and its pages (with name, revision, contentRevision and effective tag). Start from a workspace's Home with workspaceId. "+
		"Tags are \"ai\" or \"non_ai\", absent for none; you cannot change anything under non_ai. Paginated by nextCursor.",
		reads, folderParams, a.listFolder)
}

func (a *adapter) addKBReadFolderTool(s *sdk.Server) {
	add(s, "kb_read_folder", "Read a folder's pages", "Read the pages directly in a folder as Markdown, as many as fit "+
		"one response; call again with nextCursor for the rest.", reads, folderParams, a.readFolder)
}

func (a *adapter) addKBCreateFolderTool(s *sdk.Server) {
	add(s, "kb_create_folder", "Create a folder", "Create a folder inside another folder.", adds,
		[]param{orgIDParam, required(text("parentId", "id of the folder to create it in")),
			required(text("name", "folder name, unique among its siblings, without \"/\"")),
			text("folderId", "optional UUIDv7 for the new folder: repeating the call with it creates nothing new")},
		func(ctx context.Context, c call, in struct {
			OrgID    string `json:"orgId"`
			ParentID string `json:"parentId"`
			Name     string `json:"name"`
			FolderID string `json:"folderId"`
		}) (any, error) {
			return a.folderCommand(ctx, c, kb.CmdCreateFolder, map[string]any{
				"orgId": in.OrgID, "folderId": entityID(in.FolderID), "parentId": in.ParentID, "name": in.Name})
		})
}

func (a *adapter) addKBRenameFolderTool(s *sdk.Server) {
	type folderName struct {
		OrgID    string `json:"orgId"`
		FolderID string `json:"folderId"`
		Name     string `json:"name"`
	}
	add(s, "kb_rename_folder", "Rename a folder", "Rename a folder. The last write wins.", changes,
		[]param{orgIDParam, folderIDParam, required(text("name", "new name"))},
		func(ctx context.Context, c call, in folderName) (any, error) {
			return a.folderCommand(ctx, c, kb.CmdRenameFolder, map[string]any{"orgId": in.OrgID, "folderId": in.FolderID, "name": in.Name})
		})
}

func (a *adapter) addKBMoveFolderTool(s *sdk.Server) {
	add(s, "kb_move_folder", "Move a folder", "Move a folder, with everything in it, into another folder of the same knowledge base.",
		changes, []param{orgIDParam, folderIDParam, required(text("parentId", "id of the folder to move it into"))},
		func(ctx context.Context, c call, in struct {
			OrgID    string `json:"orgId"`
			FolderID string `json:"folderId"`
			ParentID string `json:"parentId"`
		}) (any, error) {
			return a.folderCommand(ctx, c, kb.CmdMoveFolder, map[string]any{"orgId": in.OrgID, "folderId": in.FolderID, "parentId": in.ParentID})
		})
}

func (a *adapter) addKBSetFolderPurposeTool(s *sdk.Server) {
	add(s, "kb_set_folder_purpose", "Set a folder's purpose", "Say in one short line what a folder holds, such as \"ADRs\" or "+
		"\"API spec\". Folder listings return it. An empty purpose clears it.", changes,
		[]param{orgIDParam, folderIDParam, required(text("purpose", "one line, at most 500 characters"))},
		func(ctx context.Context, c call, in struct {
			OrgID    string `json:"orgId"`
			FolderID string `json:"folderId"`
			Purpose  string `json:"purpose"`
		}) (any, error) {
			return a.folderCommand(ctx, c, kb.CmdSetFolderPurpose, map[string]any{"orgId": in.OrgID, "folderId": in.FolderID, "purpose": in.Purpose})
		})
}
