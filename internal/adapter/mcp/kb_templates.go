package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Page templates.

func (a *adapter) addKBListTemplatesTool(s *sdk.Server) {
	add(s, "kb_list_templates", "List page templates", "List a workspace's page templates: ordinary pages marked as "+
		"templates, each with its page id, name, folder id and folder path. Create a page from one with kb_create_page "+
		"and templateId. Templates under the non_ai tag are not offered to agents.", reads,
		[]param{orgIDParam, workspaceIDParam},
		func(ctx context.Context, c call, in struct {
			OrgID       string `json:"orgId"`
			WorkspaceID string `json:"workspaceId"`
		}) (any, error) {
			list, ok, err := a.kb.Templates(ctx, c.token.Actor(c.client, c.agent), in.OrgID, in.WorkspaceID)
			if err != nil {
				return nil, err
			}
			if !ok {
				return nil, shared.NotFound("knowledge base")
			}
			return map[string]any{"templates": list}, nil
		})
}

func (a *adapter) addKBSetTemplateTool(s *sdk.Server) {
	add(s, "kb_set_template", "Mark a page as a template", "Mark a page as a template (isTemplate true) or no longer one "+
		"(false). A template is an ordinary page that is offered when people create a page in its workspace; a page made "+
		"from it copies its content. The last write wins.", changes,
		[]param{orgIDParam, pageIDParam, required(boolean("isTemplate", "true to mark the page as a template, false to unmark it"))},
		func(ctx context.Context, c call, in struct {
			OrgID      string `json:"orgId"`
			PageID     string `json:"pageId"`
			IsTemplate bool   `json:"isTemplate"`
		}) (any, error) {
			return a.pageCommand(ctx, c, kb.CmdSetPageTemplate, map[string]any{"orgId": in.OrgID, "pageId": in.PageID, "isTemplate": in.IsTemplate})
		})
}
