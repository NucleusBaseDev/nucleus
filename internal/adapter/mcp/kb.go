package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// The knowledge-base tools (FR-58): each wraps kb's commands and queries.
// Markdown is converted by kb, never here.

type folderEntry struct {
	FolderID string  `json:"folderId"`
	ParentID *string `json:"parentId,omitempty"`
	Name     string  `json:"name"`
	IsHome   bool    `json:"isHome,omitempty"`
	Purpose  string  `json:"purpose,omitempty"`
	// Tag is the effective tag.
	Tag      kb.Tag `json:"tag,omitempty"`
	Revision int64  `json:"revision"`
}

func newFolderEntry(f kb.Folder, effective kb.Tag) folderEntry {
	return folderEntry{FolderID: f.ID, ParentID: f.ParentID, Name: f.Name, IsHome: f.IsHome, Purpose: f.Purpose,
		Tag: effective, Revision: f.Revision}
}

type pageEntry struct {
	PageID          string `json:"pageId"`
	FolderID        string `json:"folderId"`
	Name            string `json:"name"`
	Revision        int64  `json:"revision"`
	ContentRevision int64  `json:"contentRevision"`
	// Tag is the effective tag.
	Tag kb.Tag `json:"tag,omitempty"`
	// IsTemplate: the page is a template for new pages (FR-36).
	IsTemplate bool     `json:"isTemplate,omitempty"`
	Warnings   []string `json:"warnings,omitempty"`
}

func newPageEntry(p kb.PageMeta, effective kb.Tag) pageEntry {
	return pageEntry{PageID: p.ID, FolderID: p.FolderID, Name: p.Name, Revision: p.Revision,
		ContentRevision: p.ContentRevision, Tag: effective, IsTemplate: p.IsTemplate}
}

type folderListing struct {
	Folder     folderEntry   `json:"folder"`
	Folders    []folderEntry `json:"folders"`
	Pages      []pageEntry   `json:"pages"`
	NextCursor string        `json:"nextCursor,omitempty"`
}

type pageRead struct {
	pageEntry
	WorkspaceID string       `json:"workspaceId"`
	Markdown    string       `json:"markdown"`
	Sections    []kb.Section `json:"sections"`
}

type sectionRead struct {
	PageID          string     `json:"pageId"`
	ContentRevision int64      `json:"contentRevision"`
	Section         kb.Section `json:"section"`
	Markdown        string     `json:"markdown"`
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

type linkedBlock struct {
	pageEntry
	BlockID string `json:"blockId"`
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
		home, ok, err := a.kb.HomeFolder(ctx, c.token.Actor(c.client), in.OrgID, in.WorkspaceID)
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
		l, ok, err := a.kb.ListFolder(ctx, c.token.Actor(c.client), in.OrgID, id, after, folderBatch)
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
		l, ok, err := a.kb.FolderPages(ctx, c.token.Actor(c.client), in.OrgID, id, last, readBatch)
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

type pageArgs struct {
	OrgID  string `json:"orgId"`
	PageID string `json:"pageId"`
}

func (a *adapter) readPage(ctx context.Context, c call, in pageArgs) (any, error) {
	p, ok, err := a.kb.PageMarkdown(ctx, c.token.Actor(c.client), in.OrgID, in.PageID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(kb.KindPage)
	}
	return pageRead{pageEntry: newPageEntry(p.PageMeta, p.EffectiveTag), WorkspaceID: p.WorkspaceID,
		Markdown: p.Markdown, Sections: p.Sections}, nil
}

type sectionArgs struct {
	OrgID   string `json:"orgId"`
	PageID  string `json:"pageId"`
	Section string `json:"section"`
}

func (a *adapter) readSection(ctx context.Context, c call, in sectionArgs) (any, error) {
	s, ok, err := a.kb.Section(ctx, c.token.Actor(c.client), in.OrgID, in.PageID, in.Section)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(kb.KindPage)
	}
	return sectionRead{PageID: s.PageID, ContentRevision: s.ContentRevision, Section: s.Section, Markdown: s.Markdown}, nil
}

// folderCommand and pageCommand dispatch a kb command and render its row.
func (a *adapter) folderCommand(ctx context.Context, c call, name string, payload map[string]any) (any, error) {
	var res kb.FolderWritten
	if err := a.dispatch(ctx, c, name, payload, &res); err != nil {
		return nil, err
	}
	return newFolderEntry(res.Folder, res.EffectiveTag), nil
}

func (a *adapter) pageCommand(ctx context.Context, c call, name string, payload map[string]any) (any, error) {
	var res kb.PageWritten
	if err := a.dispatch(ctx, c, name, payload, &res); err != nil {
		return nil, err
	}
	out := newPageEntry(res.PageMeta, res.EffectiveTag)
	out.Warnings = res.Warnings
	return out, nil
}

// markdownHelp is told to agents on every tool that writes Markdown.
const markdownHelp = "Markdown is GitHub flavored, with ==highlight==, > [!NOTE] callouts and <details> toggles. " +
	"Raw HTML is dropped, except in an HTML block, which shows it in an isolated frame: a line :::html, the HTML as it is, " +
	"then a line :::. Use longer fences (::::html then ::::) when a line of the HTML starts with colons. An HTML block that " +
	"isn't closed is refused, and one holds at most 512 KB of HTML. It reads back the same way, so change just the part you " +
	"need; HTML that text can't hold exactly (such as carriage returns) reads as :::html{base64=...}, which is accepted too. " +
	"Write results include warnings when content or unsafe URLs are dropped. Reference an issue as [BLD-3] (its key), and link a page as " +
	"[text](nucleus://page/Folder/Page%20name) (its path from Home, spaces as %20). Link a section of a page by its " +
	"heading, as [text](nucleus://page/Folder/Page%20name#Heading%20text) (the heading's text or path, or its id), and a " +
	"heading of the same page as [text](#Heading%20text). An unknown key stays plain text, and a link that resolves to " +
	"nothing stays an ordinary link with the warning unresolved_link:<href>. Show an image as ![alt](https://...) or, " +
	"after file_upload, ![alt](nucleus://file/<id>); an uploaded file as an attachment card on its own lines: " +
	":::attachment{id=<id>} then :::. Keep the image and attachment lines you read when you write content back. " +
	"A ```mermaid fenced code block is a Mermaid diagram, kept exactly as written."

func (a *adapter) addKBTools(s *sdk.Server) {
	orgID := required(text("orgId", "organization id, from org_list"))
	pageID := required(text("pageId", "page id"))
	folderID := required(text("folderId", "folder id"))
	cursor := text("cursor", "nextCursor of the previous page; omit for the first page")
	base := required(number("baseContentRevision", "the contentRevision your change is based on"))
	where := []param{orgID, text("folderId", "folder id (or give workspaceId)"),
		text("workspaceId", "workspace id, for its Home folder (instead of folderId)"), cursor}

	add(s, "kb_list_folder", "List a folder", "List a knowledge-base folder: its folders (with purpose and effective tag) "+
		"and its pages (with name, revision, contentRevision and effective tag). Start from a workspace's Home with workspaceId. "+
		"Tags are \"ai\" or \"non_ai\", absent for none; you cannot change anything under non_ai. Paginated by nextCursor.",
		reads, where, a.listFolder)
	add(s, "kb_read_folder", "Read a folder's pages", "Read the pages directly in a folder as Markdown, as many as fit "+
		"one response; call again with nextCursor for the rest.", reads, where, a.readFolder)
	add(s, "kb_read_page", "Read a page", "Read one page: its canonical Markdown, revision, contentRevision, effective tag "+
		"and section index [{id, level, text, path}].", reads, []param{orgID, pageID}, a.readPage)
	add(s, "kb_read_section", "Read a section", "Read one section of a page (a heading and everything under it) as Markdown, "+
		"with the page's contentRevision.", reads, []param{orgID, pageID,
		required(text("section", "the heading's block id, its text, or a path such as \"Design > API\""))}, a.readSection)

	add(s, "kb_update_section", "Update a section", "Replace one section of a page (a heading and everything under it) "+
		"with Markdown, without resending the rest; every block outside the section is kept exactly. The Markdown must "+
		"start with the section's heading (change it to rename the section); empty Markdown deletes the section. A "+
		"section that does not exist is refused with the page's sections, unless you give after: then it is added after "+
		"that section, or at the end of the page for \"end\". Send the page's contentRevision (from kb_read_page or "+
		"kb_read_section): if the page changed since, the answer is stale_revision with the latest contentRevision, the "+
		"section and its markdown. "+markdownHelp, changes,
		[]param{orgID, pageID,
			required(text("section", "the heading's block id, its text, or a path such as \"Design > API\"")),
			required(text("markdown", "the section's new Markdown, starting with its heading; empty to delete it")), base,
			text("after", "only for a new section: the section to add it after, or \"end\"")},
		func(ctx context.Context, c call, in struct {
			OrgID               string `json:"orgId"`
			PageID              string `json:"pageId"`
			Section             string `json:"section"`
			Markdown            string `json:"markdown"`
			BaseContentRevision int64  `json:"baseContentRevision"`
			After               string `json:"after"`
		}) (any, error) {
			return a.pageCommand(ctx, c, kb.CmdUpdatePageSection, map[string]any{"orgId": in.OrgID, "pageId": in.PageID,
				"section": in.Section, "markdown": in.Markdown, "baseContentRevision": in.BaseContentRevision, "after": in.After})
		})

	add(s, "kb_create_folder", "Create a folder", "Create a folder inside another folder.", adds,
		[]param{orgID, required(text("parentId", "id of the folder to create it in")),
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

	add(s, "kb_create_page", "Create a page", "Create a page in a folder from Markdown, or as a copy of a template "+
		"(templateId, from kb_list_templates; a template is an ordinary page marked with kb_set_template). The copy takes the "+
		"template's content and, unless you give name, its name; it is an ordinary page, and the template is not changed. "+
		"The name is the title: do not repeat it as a heading. "+markdownHelp, adds,
		[]param{orgID, required(text("folderId", "id of the folder to create it in")),
			text("name", "page name, unique in the folder, without \"/\"; required unless templateId is given"),
			text("markdown", "page content; omit for an empty page"),
			text("templateId", "id of a template page of the same workspace to copy, instead of markdown"),
			text("pageId", "optional UUIDv7 for the new page: repeating the call with it creates nothing new")},
		func(ctx context.Context, c call, in struct {
			OrgID      string  `json:"orgId"`
			FolderID   string  `json:"folderId"`
			Name       string  `json:"name"`
			Markdown   *string `json:"markdown"`
			TemplateID string  `json:"templateId"`
			PageID     string  `json:"pageId"`
		}) (any, error) {
			payload := map[string]any{"orgId": in.OrgID, "pageId": entityID(in.PageID), "folderId": in.FolderID, "name": in.Name}
			if in.Markdown != nil {
				payload["markdown"] = *in.Markdown
			}
			if in.TemplateID != "" {
				payload["templateId"] = in.TemplateID
			}
			return a.pageCommand(ctx, c, kb.CmdCreatePage, payload)
		})
	add(s, "kb_list_templates", "List page templates", "List a workspace's page templates: ordinary pages marked as "+
		"templates, each with its page id, name, folder id and folder path. Create a page from one with kb_create_page "+
		"and templateId. Templates under the non_ai tag are not offered to agents.", reads,
		[]param{orgID, required(text("workspaceId", "workspace id, from org_list"))},
		func(ctx context.Context, c call, in struct {
			OrgID       string `json:"orgId"`
			WorkspaceID string `json:"workspaceId"`
		}) (any, error) {
			list, ok, err := a.kb.Templates(ctx, c.token.Actor(c.client), in.OrgID, in.WorkspaceID)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, shared.NotFound("knowledge base")
			}
			return map[string]any{"templates": list}, nil
		})
	add(s, "kb_set_template", "Mark a page as a template", "Mark a page as a template (isTemplate true) or no longer one "+
		"(false). A template is an ordinary page that is offered when people create a page in its workspace; a page made "+
		"from it copies its content. The last write wins.", changes,
		[]param{orgID, pageID, required(boolean("isTemplate", "true to mark the page as a template, false to unmark it"))},
		func(ctx context.Context, c call, in struct {
			OrgID      string `json:"orgId"`
			PageID     string `json:"pageId"`
			IsTemplate bool   `json:"isTemplate"`
		}) (any, error) {
			return a.pageCommand(ctx, c, kb.CmdSetPageTemplate, map[string]any{"orgId": in.OrgID, "pageId": in.PageID, "isTemplate": in.IsTemplate})
		})

	add(s, "kb_update_page", "Update a page", "Replace a page's whole content with Markdown; blocks you leave unchanged keep their "+
		"ids. Read the page first and send its contentRevision: if the page changed since, the answer is stale_revision "+
		"with the latest contentRevision and markdown to redo your change on. "+markdownHelp, changes,
		[]param{orgID, pageID, required(text("markdown", "the page's whole new content")), base},
		func(ctx context.Context, c call, in struct {
			OrgID               string `json:"orgId"`
			PageID              string `json:"pageId"`
			Markdown            string `json:"markdown"`
			BaseContentRevision int64  `json:"baseContentRevision"`
		}) (any, error) {
			return a.pageCommand(ctx, c, kb.CmdUpdatePageContent, map[string]any{"orgId": in.OrgID, "pageId": in.PageID,
				"markdown": in.Markdown, "baseContentRevision": in.BaseContentRevision})
		})

	type folderName struct {
		OrgID    string `json:"orgId"`
		FolderID string `json:"folderId"`
		Name     string `json:"name"`
	}
	add(s, "kb_rename_folder", "Rename a folder", "Rename a folder. The last write wins.", changes,
		[]param{orgID, folderID, required(text("name", "new name"))},
		func(ctx context.Context, c call, in folderName) (any, error) {
			return a.folderCommand(ctx, c, kb.CmdRenameFolder, map[string]any{"orgId": in.OrgID, "folderId": in.FolderID, "name": in.Name})
		})
	add(s, "kb_rename_page", "Rename a page", "Rename a page. The last write wins.", changes,
		[]param{orgID, pageID, required(text("name", "new name"))},
		func(ctx context.Context, c call, in struct {
			OrgID  string `json:"orgId"`
			PageID string `json:"pageId"`
			Name   string `json:"name"`
		}) (any, error) {
			return a.pageCommand(ctx, c, kb.CmdRenamePage, map[string]any{"orgId": in.OrgID, "pageId": in.PageID, "name": in.Name})
		})
	add(s, "kb_move_folder", "Move a folder", "Move a folder, with everything in it, into another folder of the same knowledge base.",
		changes, []param{orgID, folderID, required(text("parentId", "id of the folder to move it into"))},
		func(ctx context.Context, c call, in struct {
			OrgID    string `json:"orgId"`
			FolderID string `json:"folderId"`
			ParentID string `json:"parentId"`
		}) (any, error) {
			return a.folderCommand(ctx, c, kb.CmdMoveFolder, map[string]any{"orgId": in.OrgID, "folderId": in.FolderID, "parentId": in.ParentID})
		})
	add(s, "kb_move_page", "Move a page", "Move a page into another folder of the same knowledge base.", changes,
		[]param{orgID, pageID, required(text("folderId", "id of the folder to move it into"))},
		func(ctx context.Context, c call, in struct {
			OrgID    string `json:"orgId"`
			PageID   string `json:"pageId"`
			FolderID string `json:"folderId"`
		}) (any, error) {
			return a.pageCommand(ctx, c, kb.CmdMovePage, map[string]any{"orgId": in.OrgID, "pageId": in.PageID, "folderId": in.FolderID})
		})
	add(s, "kb_set_folder_purpose", "Set a folder's purpose", "Say in one short line what a folder holds, such as \"ADRs\" or "+
		"\"API spec\". Folder listings return it. An empty purpose clears it.", changes,
		[]param{orgID, folderID, required(text("purpose", "one line, at most 500 characters"))},
		func(ctx context.Context, c call, in struct {
			OrgID    string `json:"orgId"`
			FolderID string `json:"folderId"`
			Purpose  string `json:"purpose"`
		}) (any, error) {
			return a.folderCommand(ctx, c, kb.CmdSetFolderPurpose, map[string]any{"orgId": in.OrgID, "folderId": in.FolderID, "purpose": in.Purpose})
		})
	add(s, "kb_set_ai_tag", "Mark as AI", "Tag a folder or page \"ai\": content meant to be written by agents; a folder's tag "+
		"applies to everything in it. Only users can remove it.", adds,
		[]param{orgID, text("pageId", "the page to tag (or give folderId)"), text("folderId", "the folder to tag (instead of pageId)")},
		func(ctx context.Context, c call, in struct {
			OrgID    string `json:"orgId"`
			PageID   string `json:"pageId"`
			FolderID string `json:"folderId"`
		}) (any, error) {
			if (in.PageID == "") == (in.FolderID == "") {
				return nil, badArguments("give pageId or folderId")
			}
			if in.PageID != "" {
				return a.pageCommand(ctx, c, kb.CmdSetAITag, map[string]any{"orgId": in.OrgID, "itemKind": kb.KindPage, "itemId": in.PageID})
			}
			return a.folderCommand(ctx, c, kb.CmdSetAITag, map[string]any{"orgId": in.OrgID, "itemKind": kb.KindFolder, "itemId": in.FolderID})
		})
	add(s, "kb_link_page", "Add a link to a page", "Append to a page a paragraph holding one link: to another page (targetPageId), "+
		"to a section of a page (targetPageId and section) or to an issue (issueKey). It changes the page's content, so send "+
		"the page's contentRevision. To link an issue to a page without changing the page, use issue_link_page.", adds,
		[]param{orgID, required(text("pageId", "the page to add the link to")), base,
			text("targetPageId", "id of the page to link to (or give issueKey)"),
			text("section", "a heading of the target page: block id, text or path"),
			text("issueKey", "key of the issue to link to, such as BLD-3"),
			text("text", "link text; by default the key, page name or heading")},
		func(ctx context.Context, c call, in struct {
			OrgID               string `json:"orgId"`
			PageID              string `json:"pageId"`
			BaseContentRevision int64  `json:"baseContentRevision"`
			TargetPageID        string `json:"targetPageId"`
			Section             string `json:"section"`
			IssueKey            string `json:"issueKey"`
			Text                string `json:"text"`
		}) (any, error) {
			var res kb.PageLinked
			if err := a.dispatch(ctx, c, kb.CmdLinkPage, map[string]any{"orgId": in.OrgID, "pageId": in.PageID,
				"baseContentRevision": in.BaseContentRevision, "targetPageId": in.TargetPageID, "section": in.Section,
				"issueKey": in.IssueKey, "text": in.Text}, &res); err != nil {
				return nil, err
			}
			return linkedBlock{pageEntry: newPageEntry(res.PageMeta, res.EffectiveTag), BlockID: res.BlockID}, nil
		})
}
