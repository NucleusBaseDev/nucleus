package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Pages: reading, creating and changing them.

type pageRead struct {
	pageEntry
	WorkspaceID string       `json:"workspaceId"`
	Markdown    string       `json:"markdown"`
	Sections    []kb.Section `json:"sections"`
	// ChoicesDone says who finished choosing in the page's choice lists.
	ChoicesDone *pipeline.ChoicesDone `json:"choicesDone"`
}

type linkedBlock struct {
	pageEntry
	BlockID string `json:"blockId"`
}

type pageArgs struct {
	OrgID  string `json:"orgId"`
	PageID string `json:"pageId"`
}

func (a *adapter) readPage(ctx context.Context, c call, in pageArgs) (any, error) {
	p, ok, err := a.kb.PageMarkdown(ctx, c.token.Actor(c.client, c.agent), in.OrgID, in.PageID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(kb.KindPage)
	}
	return pageRead{pageEntry: newPageEntry(p.PageMeta, p.EffectiveTag), WorkspaceID: p.WorkspaceID,
		Markdown: p.Markdown, Sections: p.Sections, ChoicesDone: p.ChoicesDone}, nil
}

func (a *adapter) addKBReadPageTool(s *sdk.Server) {
	add(s, "kb_read_page", "Read a page", "Read one page: its canonical Markdown, revision, contentRevision, effective tag "+
		"and section index [{id, level, text, path}]. "+choicesDoneHelp, reads, []param{orgIDParam, pageIDParam}, a.readPage)
}

func (a *adapter) addKBCreatePageTool(s *sdk.Server) {
	add(s, "kb_create_page", "Create a page", "Create a page in a folder from Markdown, or as a copy of a template "+
		"(templateId, from kb_list_templates; a template is an ordinary page marked with kb_set_template). The copy takes the "+
		"template's content and, unless you give name, its name; it is an ordinary page, and the template is not changed. "+
		"The name is the title: do not repeat it as a heading. "+markdownHelp, adds,
		[]param{orgIDParam, required(text("folderId", "id of the folder to create it in")),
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
}

func (a *adapter) addKBUpdatePageTool(s *sdk.Server) {
	add(s, "kb_update_page", "Update a page", "Replace a page's whole content with Markdown; blocks you leave unchanged keep their "+
		"ids. Read the page first and send its contentRevision: if the page changed since, the answer is stale_revision "+
		"with the latest contentRevision and markdown to redo your change on. "+markdownHelp, changes,
		[]param{orgIDParam, pageIDParam, required(text("markdown", "the page's whole new content")), baseRevisionParam},
		func(ctx context.Context, c call, in struct {
			OrgID               string `json:"orgId"`
			PageID              string `json:"pageId"`
			Markdown            string `json:"markdown"`
			BaseContentRevision int64  `json:"baseContentRevision"`
		}) (any, error) {
			return a.pageCommand(ctx, c, kb.CmdUpdatePageContent, map[string]any{"orgId": in.OrgID, "pageId": in.PageID,
				"markdown": in.Markdown, "baseContentRevision": in.BaseContentRevision})
		})
}

func (a *adapter) addKBRenamePageTool(s *sdk.Server) {
	add(s, "kb_rename_page", "Rename a page", "Rename a page. The last write wins.", changes,
		[]param{orgIDParam, pageIDParam, required(text("name", "new name"))},
		func(ctx context.Context, c call, in struct {
			OrgID  string `json:"orgId"`
			PageID string `json:"pageId"`
			Name   string `json:"name"`
		}) (any, error) {
			return a.pageCommand(ctx, c, kb.CmdRenamePage, map[string]any{"orgId": in.OrgID, "pageId": in.PageID, "name": in.Name})
		})
}

func (a *adapter) addKBMovePageTool(s *sdk.Server) {
	add(s, "kb_move_page", "Move a page", "Move a page into another folder of the same knowledge base.", changes,
		[]param{orgIDParam, pageIDParam, required(text("folderId", "id of the folder to move it into"))},
		func(ctx context.Context, c call, in struct {
			OrgID    string `json:"orgId"`
			PageID   string `json:"pageId"`
			FolderID string `json:"folderId"`
		}) (any, error) {
			return a.pageCommand(ctx, c, kb.CmdMovePage, map[string]any{"orgId": in.OrgID, "pageId": in.PageID, "folderId": in.FolderID})
		})
}

func (a *adapter) addKBLinkPageTool(s *sdk.Server) {
	add(s, "kb_link_page", "Add a link to a page", "Append to a page a paragraph holding one link: to another page (targetPageId), "+
		"to a section of a page (targetPageId and section) or to an issue (issueKey). It changes the page's content, so send "+
		"the page's contentRevision. To link an issue to a page without changing the page, use issue_link_page.", adds,
		[]param{orgIDParam, required(text("pageId", "the page to add the link to")), baseRevisionParam,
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
