package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/search"
)

type searchArgs struct {
	OrgID      string   `json:"orgId"`
	Query      string   `json:"query"`
	Workspaces []string `json:"workspaces"`
	Projects   []string `json:"projects"`
	Kind       string   `json:"kind"`
	Limit      int      `json:"limit"`
}

func (a *adapter) addSearchTools(s *sdk.Server) {
	ids := func(name, what string) param {
		return param{name: name, schema: map[string]any{"type": "array", "items": map[string]any{"type": "string"},
			"maxItems": 50, "description": what}}
	}
	add(s, "search", "Search the organization", "Search the pages and issues of one organization that you can read, "+
		"best match first: titles and full text (page text, issue descriptions; not comments). Every word must match; "+
		"the last may be the start of a word. An issue key such as BLD-3 finds that issue first. Each result has its "+
		"kind, id, title, key (issues), workspace, project or folder, and snippet: the matching text in runs, the "+
		"matching runs marked match. Read a result with kb_read_page (its id) or issue_get (its key).", reads,
		[]param{required(text("orgId", "organization id, from org_list")), required(text("query", "the words to find, or an issue key")),
			ids("workspaces", "workspace ids to search in, from org_list; by default all"),
			ids("projects", "project ids to search in, from org_list; issues only; by default all"),
			enum("kind", "page or issue; by default both", []string{search.KindPage, search.KindIssue}),
			param{name: "limit", schema: map[string]any{"type": "integer", "minimum": 1, "maximum": search.MaxResults,
				"description": "most results to return; by default and at most 20"}}},
		func(ctx context.Context, c call, in searchArgs) (any, error) {
			return a.search.Search(ctx, c.token.Actor(c.client), in.OrgID, search.Input{
				Q: in.Query, WorkspaceIDs: in.Workspaces, ProjectIDs: in.Projects, Kind: in.Kind, Limit: in.Limit})
		})
}
