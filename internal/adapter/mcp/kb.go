package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
)

// The knowledge-base tools (FR-58): each wraps kb's commands and queries.
// Markdown is converted by kb, never here.
// One file holds each topic, kb_*.go: a function per tool, and what it runs.

func (a *adapter) addKBTools(s *sdk.Server) {
	a.addKBListFolderTool(s)
	a.addKBReadFolderTool(s)
	a.addKBReadPageTool(s)
	a.addKBReadSectionTool(s)
	a.addKBUpdateSectionTool(s)
	a.addKBCreateFolderTool(s)
	a.addKBCreatePageTool(s)
	a.addKBListTemplatesTool(s)
	a.addKBSetTemplateTool(s)
	a.addKBSetChoicesDoneTool(s)
	a.addKBUpdatePageTool(s)
	a.addKBRenameFolderTool(s)
	a.addKBRenamePageTool(s)
	a.addKBMoveFolderTool(s)
	a.addKBMovePageTool(s)
	a.addKBSetFolderPurposeTool(s)
	a.addKBSetAITagTool(s)
	a.addKBLinkPageTool(s)
}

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
	"A checklist (lines - [ ] and - [x]) is a list of things to do. To let the reader choose instead, put the checklist between " +
	"a line :::choose-one (at most one item ticked) or :::choose-any (any number ticked) and a line :::, with nothing else " +
	"between them. A choose-one list with two ticked items is refused. Keep these lines when you write content back: without " +
	"them the list is things to do again. A checklist inside an item is a list of its own, things to do unless it has its own lines. " +
	"A ```mermaid fenced code block is a Mermaid diagram, kept exactly as written."

func (a *adapter) addKBSetAITagTool(s *sdk.Server) {
	add(s, "kb_set_ai_tag", "Mark as AI", "Tag a folder or page \"ai\": content meant to be written by agents; a folder's tag "+
		"applies to everything in it. Only users can remove it.", adds,
		[]param{orgIDParam, text("pageId", "the page to tag (or give folderId)"), text("folderId", "the folder to tag (instead of pageId)")},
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
}
