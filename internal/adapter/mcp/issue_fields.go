package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// The tools that set one of an issue's fields, or its place in the order.

func (a *adapter) addIssueSetTitleTool(s *sdk.Server) {
	add(s, "issue_set_title", "Rename an issue", "Set an issue's title. The last write wins.", changes,
		[]param{orgIDParam, keyParam, titleParam},
		func(ctx context.Context, c call, in struct {
			OrgID string `json:"orgId"`
			Key   string `json:"key"`
			Title string `json:"title"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdSetTitle, keyArgs{in.OrgID, in.Key}, map[string]any{"title": in.Title})
		})
}

func (a *adapter) addIssueSetStatusTool(s *sdk.Server) {
	add(s, "issue_set_status", "Set an issue's status", "Move an issue to a status. The last write wins; an unknown status is "+
		"refused with the valid ones.", changes,
		[]param{orgIDParam, keyParam, required(text("status", "status name or id, from issue_list"))},
		func(ctx context.Context, c call, in struct {
			OrgID  string `json:"orgId"`
			Key    string `json:"key"`
			Status string `json:"status"`
		}) (any, error) {
			if in.Status == "" {
				return nil, badArguments("status must not be empty")
			}
			return a.issueCommand(ctx, c, issues.CmdSetStatus, keyArgs{in.OrgID, in.Key}, map[string]any{"status": in.Status})
		})
}

func (a *adapter) addIssueSetTypeTool(s *sdk.Server) {
	add(s, "issue_set_type", "Set an issue's type", "Change an issue's type to another type of its project. The last write "+
		"wins; an unknown type is refused with the valid ones.", changes,
		[]param{orgIDParam, keyParam, required(text("type", "type name or id, from issue_list"))},
		func(ctx context.Context, c call, in struct {
			OrgID string `json:"orgId"`
			Key   string `json:"key"`
			Type  string `json:"type"`
		}) (any, error) {
			if in.Type == "" {
				return nil, badArguments("type must not be empty")
			}
			return a.issueCommand(ctx, c, issues.CmdSetType, keyArgs{in.OrgID, in.Key}, map[string]any{"type": in.Type})
		})
}

func (a *adapter) addIssueSetPriorityTool(s *sdk.Server) {
	add(s, "issue_set_priority", "Set an issue's priority", "Set an issue's priority: none, low, medium, high or urgent. "+
		"The last write wins.", changes,
		[]param{orgIDParam, keyParam, required(enum("priority", "none, low, medium, high or urgent", issues.Priorities))},
		func(ctx context.Context, c call, in struct {
			OrgID    string `json:"orgId"`
			Key      string `json:"key"`
			Priority string `json:"priority"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdSetPriority, keyArgs{in.OrgID, in.Key}, map[string]any{"priority": in.Priority})
		})
}

func (a *adapter) addIssueSetAssigneeTool(s *sdk.Server) {
	add(s, "issue_set_assignee", "Assign an issue", "Assign an issue to a member of its project, by username (issue_list "+
		"lists the members), or unassign it with an empty assignee. The last write wins; someone who is not a member is "+
		"refused with the valid usernames.", changes,
		[]param{orgIDParam, keyParam, required(text("assignee", "the member's username; empty to unassign"))},
		func(ctx context.Context, c call, in struct {
			OrgID    string `json:"orgId"`
			Key      string `json:"key"`
			Assignee string `json:"assignee"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdSetAssignee, keyArgs{in.OrgID, in.Key}, map[string]any{"assignee": in.Assignee})
		})
}

func labelsParam(name, what string) param {
	return param{name: name, schema: map[string]any{"type": "array", "maxItems": issues.MaxLabelChange,
		"items": map[string]any{"type": "string"}, "description": what}}
}

func (a *adapter) addIssueChangeLabelsTool(s *sdk.Server) {
	add(s, "issue_change_labels", "Change an issue's labels", "Add and remove labels of an issue in one change, by "+
		"name or id (issue_list lists the project's labels). Labels not named stay as they are; removing one the issue "+
		"does not carry changes nothing. A label to add that is not one of the project's is refused with the valid ones.",
		changes, []param{orgIDParam, keyParam, labelsParam("add", "labels to add"), labelsParam("remove", "labels to remove")},
		func(ctx context.Context, c call, in struct {
			OrgID  string   `json:"orgId"`
			Key    string   `json:"key"`
			Add    []string `json:"add"`
			Remove []string `json:"remove"`
		}) (any, error) {
			if len(in.Add) == 0 && len(in.Remove) == 0 {
				return nil, badArguments("give labels to add or remove")
			}
			return a.issueCommand(ctx, c, issues.CmdChangeLabels, keyArgs{in.OrgID, in.Key},
				map[string]any{"add": in.Add, "remove": in.Remove})
		})
}

func (a *adapter) addIssueSetDueDateTool(s *sdk.Server) {
	add(s, "issue_set_due_date", "Set an issue's due date", "Set an issue's due date, a calendar date written "+
		"YYYY-MM-DD with no time, or clear it with an empty dueDate. The last write wins.", changes,
		[]param{orgIDParam, keyParam, required(text("dueDate", "YYYY-MM-DD; empty to clear"))},
		func(ctx context.Context, c call, in struct {
			OrgID   string `json:"orgId"`
			Key     string `json:"key"`
			DueDate string `json:"dueDate"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdSetDueDate, keyArgs{in.OrgID, in.Key}, map[string]any{"dueDate": in.DueDate})
		})
}

func (a *adapter) addIssueSetParentTool(s *sdk.Server) {
	add(s, "issue_set_parent", "Set an issue's parent", "Make an issue a sub-issue of another issue of the same project, "+
		"by key, or a top-level issue again with an empty parent. The last write wins. A parent in another project is refused "+
		"(parent_project), and so is the issue itself or one of its sub-issues at any depth (cycle).", changes,
		[]param{orgIDParam, keyParam, required(text("parent", "the parent issue's key; empty for none"))},
		func(ctx context.Context, c call, in struct {
			OrgID  string `json:"orgId"`
			Key    string `json:"key"`
			Parent string `json:"parent"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdSetParent, keyArgs{in.OrgID, in.Key}, map[string]any{"parent": in.Parent})
		})
}

// addIssueReorderTool adds the project's order by hand (issues.Reorder).
func (a *adapter) addIssueReorderTool(s *sdk.Server) {
	add(s, "issue_reorder", "Move an issue in its project's order", "Place an issue in its project's order by hand, the one "+
		"issue_list gives with sort manual and everyone in the project shares: directly after one issue, directly before "+
		"another, or between the two. New issues go on top. The last write wins.", changes,
		[]param{orgIDParam, keyParam, text("after", "key of the issue to place it directly after"),
			text("before", "key of the issue to place it directly before")},
		func(ctx context.Context, c call, in struct {
			OrgID  string `json:"orgId"`
			Key    string `json:"key"`
			After  string `json:"after"`
			Before string `json:"before"`
		}) (any, error) {
			return a.issueCommand(ctx, c, issues.CmdReorder, keyArgs{in.OrgID, in.Key}, map[string]any{"after": in.After, "before": in.Before})
		})
}
