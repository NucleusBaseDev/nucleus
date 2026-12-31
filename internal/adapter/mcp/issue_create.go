package mcp

import (
	"context"
	"slices"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// issue_create and issue_create_many.

// newIssueParams are the arguments that say what a new issue is, for one or
// for each of a batch.
var newIssueParams = []param{
	titleParam,
	text("status", "status name or id, from issue_list; by default the first unstarted status"),
	text("type", "type name or id, from issue_list; by default the first type"),
	enum("priority", "none, low, medium, high or urgent; by default none", issues.Priorities),
	text("description", "Markdown"),
}

type createIssueArgs struct {
	OrgID       string  `json:"orgId"`
	ProjectID   string  `json:"projectId"`
	Title       string  `json:"title"`
	Status      string  `json:"status"`
	Type        string  `json:"type"`
	Priority    string  `json:"priority"`
	Description *string `json:"description"`
	IssueID     string  `json:"issueId"`
	Parent      string  `json:"parent"`
}

func (a *adapter) createIssue(ctx context.Context, c call, in createIssueArgs) (any, error) {
	payload := map[string]any{"orgId": in.OrgID, "projectId": in.ProjectID, "issueId": entityID(in.IssueID),
		"title": in.Title, "status": in.Status, "type": in.Type, "priority": in.Priority, "parent": in.Parent}
	if in.Description != nil {
		payload["markdown"] = *in.Description
	}
	var res issues.IssueWritten
	if err := a.dispatch(ctx, c, issues.CmdCreateIssue, payload, &res); err != nil {
		return nil, err
	}
	// The issue exists: a failure to name its status and type must not read
	// as a failed create.
	v, _, err := a.issues.IssueByKey(ctx, c.token.Actor(c.client, c.agent), in.OrgID, res.Key)
	if err != nil {
		a.log.WarnContext(ctx, "mcp: reading a created issue failed", "error", err.Error())
	}
	out := newIssueEntry(res.Issue, v.Statuses, v.Types, v.Labels)
	out.Warnings = res.Warnings
	return out, nil
}

type createManyArgs struct {
	OrgID     string `json:"orgId"`
	ProjectID string `json:"projectId"`
	BatchID   string `json:"batchId"`
	Issues    []struct {
		ClientID    string  `json:"clientId"`
		Title       string  `json:"title"`
		Status      string  `json:"status"`
		Type        string  `json:"type"`
		Priority    string  `json:"priority"`
		Description *string `json:"description"`
		Parent      string  `json:"parent"`
	} `json:"issues"`
}

type createdIssue struct {
	Index    int      `json:"index"`
	ClientID string   `json:"clientId,omitempty"`
	Key      string   `json:"key"`
	IssueID  string   `json:"issueId"`
	Title    string   `json:"title"`
	Warnings []string `json:"warnings,omitempty"`
}

type createdIssues struct {
	Issues []createdIssue `json:"issues"`
}

func (a *adapter) createIssues(ctx context.Context, c call, in createManyArgs) (any, error) {
	items := make([]issues.NewIssue, len(in.Issues))
	for k, i := range in.Issues {
		items[k] = issues.NewIssue{ClientID: i.ClientID, Title: i.Title, Status: i.Status, Type: i.Type, Priority: i.Priority, Markdown: i.Description, Parent: i.Parent}
	}
	var res issues.IssuesCreated
	// The batch id is the command id, so a repeated batch creates nothing.
	if err := a.dispatchAs(ctx, c, entityID(in.BatchID), issues.CmdCreateIssues, map[string]any{
		"orgId": in.OrgID, "projectId": in.ProjectID, "issues": items}, &res); err != nil {
		return nil, err
	}
	out := createdIssues{Issues: []createdIssue{}}
	for _, i := range res.Issues {
		out.Issues = append(out.Issues, createdIssue{Index: i.Index, ClientID: i.ClientID, Key: i.Key, IssueID: i.ID, Title: i.Title, Warnings: i.Warnings})
	}
	return out, nil
}

func (a *adapter) addIssueCreateTool(s *sdk.Server) {
	add(s, "issue_create", "Create an issue", "Create an issue; the server assigns its key. "+markdownHelp, adds,
		slices.Concat([]param{orgIDParam, projectIDParam}, newIssueParams, []param{
			text("parent", "key of an issue of the same project to make this a sub-issue of, such as BLD-3"),
			text("issueId", "optional UUIDv7 for the new issue: repeating the call with it creates nothing new")}),
		a.createIssue)
}

func (a *adapter) addIssueCreateManyTool(s *sdk.Server) {
	item := slices.Concat(newIssueParams, []param{
		text("clientId", "your own name for the item, echoed in results and errors"),
		text("parent", "key of an existing issue of the project to make this a sub-issue of (not another item of the batch)")})
	add(s, "issue_create_many", "Create many issues", "Create up to 100 issues in one project at once. All are created or "+
		"none: a refusal lists each refused item by index, with the valid statuses or types. Keys are returned in item "+
		"order. The descriptions of one call may hold 8 MiB of Markdown together (too_large, reason batch_markdown): "+
		"split a larger batch. Give a batchId: if the reply is lost, repeat the same call with it and nothing new is created. "+markdownHelp, adds,
		[]param{orgIDParam, projectIDParam, required(param{name: "issues", schema: map[string]any{
			"type": "array", "minItems": 1, "maxItems": issues.MaxBatch, "items": objectSchema(item),
		}}), text("batchId", "optional new UUIDv7 naming this batch, for safe retries")}, a.createIssues)
}
