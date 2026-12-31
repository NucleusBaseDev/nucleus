package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Sections of a page.

type sectionRead struct {
	PageID          string     `json:"pageId"`
	ContentRevision int64      `json:"contentRevision"`
	Section         kb.Section `json:"section"`
	Markdown        string     `json:"markdown"`
}

type sectionArgs struct {
	OrgID   string `json:"orgId"`
	PageID  string `json:"pageId"`
	Section string `json:"section"`
}

func (a *adapter) readSection(ctx context.Context, c call, in sectionArgs) (any, error) {
	s, ok, err := a.kb.Section(ctx, c.token.Actor(c.client, c.agent), in.OrgID, in.PageID, in.Section)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, shared.NotFound(kb.KindPage)
	}
	return sectionRead{PageID: s.PageID, ContentRevision: s.ContentRevision, Section: s.Section, Markdown: s.Markdown}, nil
}

func (a *adapter) addKBReadSectionTool(s *sdk.Server) {
	add(s, "kb_read_section", "Read a section", "Read one section of a page (a heading and everything under it) as Markdown, "+
		"with the page's contentRevision.", reads, []param{orgIDParam, pageIDParam,
		required(text("section", "the heading's block id, its text, or a path such as \"Design > API\""))}, a.readSection)
}

func (a *adapter) addKBUpdateSectionTool(s *sdk.Server) {
	add(s, "kb_update_section", "Update a section", "Replace one section of a page (a heading and everything under it) "+
		"with Markdown, without resending the rest; every block outside the section is kept exactly. The Markdown must "+
		"start with the section's heading (change it to rename the section); empty Markdown deletes the section. A "+
		"section that does not exist is refused with the page's sections, unless you give after: then it is added after "+
		"that section, or at the end of the page for \"end\". Send the page's contentRevision (from kb_read_page or "+
		"kb_read_section): if the page changed since, the answer is stale_revision with the latest contentRevision, the "+
		"section and its markdown. "+markdownHelp, changes,
		[]param{orgIDParam, pageIDParam,
			required(text("section", "the heading's block id, its text, or a path such as \"Design > API\"")),
			required(text("markdown", "the section's new Markdown, starting with its heading; empty to delete it")), baseRevisionParam,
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
}
