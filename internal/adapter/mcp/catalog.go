package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// project_status_*, project_type_*, project_label_*: a project's statuses,
// issue types and labels (FR-44, FR-45; BEN-24, BEN-38). Admins of the
// project only. Ids come from issue_list; each answer is the project with
// its statuses, types and labels.

func (a *adapter) addCatalogTools(s *sdk.Server) {
	orgID := required(text("orgId", "organization id, from org_list"))
	projectID := required(text("projectId", "project id, from org_list"))
	name := required(text("name", "the name, unique in the project (case ignored), up to 30 characters"))
	newID := func(kind string) param {
		return text(kind+"Id", "optional UUIDv7 for the new "+kind+": repeating the call with it creates nothing new")
	}
	type at struct {
		OrgID     string `json:"orgId"`
		ProjectID string `json:"projectId"`
	}
	run := func(ctx context.Context, c call, cmd string, in at, payload map[string]any) (any, error) {
		payload["orgId"], payload["projectId"] = in.OrgID, in.ProjectID
		var out issues.ProjectResult
		if err := a.dispatch(ctx, c, cmd, payload, &out); err != nil {
			return nil, err
		}
		return out, nil
	}

	add(s, "project_status_create", "Add a status", "Add a status at the end of a project's order. Its category "+
		"(backlog, unstarted, started or done) gives its colour and icon, and done statuses count as closed.", adds,
		[]param{orgID, projectID, name, required(enum("category", "backlog, unstarted, started or done", issues.Categories)), newID("status")},
		func(ctx context.Context, c call, in struct {
			at
			Name     string `json:"name"`
			Category string `json:"category"`
			StatusID string `json:"statusId"`
		}) (any, error) {
			return run(ctx, c, issues.CmdCreateStatus, in.at, map[string]any{"statusId": entityID(in.StatusID), "name": in.Name, "category": in.Category})
		})
	add(s, "project_type_create", "Add an issue type", "Add an issue type at the end of a project's order.", adds,
		[]param{orgID, projectID, name, newID("type")},
		func(ctx context.Context, c call, in struct {
			at
			Name   string `json:"name"`
			TypeID string `json:"typeId"`
		}) (any, error) {
			return run(ctx, c, issues.CmdCreateType, in.at, map[string]any{"typeId": entityID(in.TypeID), "name": in.Name})
		})
	add(s, "project_label_create", "Add a label", "Add a label to a project, with one of eight colours.", adds,
		[]param{orgID, projectID, name, required(enum("color", "the label's colour", issues.LabelColors)), newID("label")},
		func(ctx context.Context, c call, in struct {
			at
			Name    string `json:"name"`
			Color   string `json:"color"`
			LabelID string `json:"labelId"`
		}) (any, error) {
			return run(ctx, c, issues.CmdCreateLabel, in.at, map[string]any{"labelId": entityID(in.LabelID), "name": in.Name, "color": in.Color})
		})

	for _, k := range []struct{ kind, title, rename, del string }{
		{"status", "status", issues.CmdRenameStatus, issues.CmdDeleteStatus},
		{"type", "issue type", issues.CmdRenameType, issues.CmdDeleteType},
		{"label", "label", issues.CmdRenameLabel, issues.CmdDeleteLabel},
	} {
		id := required(text(k.kind+"Id", k.title+" id, from issue_list"))
		add(s, "project_"+k.kind+"_rename", "Rename a "+k.title, "Rename one of a project's "+k.title+"s. Issues keep it.", changes,
			[]param{orgID, projectID, id, name},
			func(ctx context.Context, c call, in struct {
				at
				StatusID string `json:"statusId"`
				TypeID   string `json:"typeId"`
				LabelID  string `json:"labelId"`
				Name     string `json:"name"`
			}) (any, error) {
				return run(ctx, c, k.rename, in.at, map[string]any{k.kind + "Id": in.StatusID + in.TypeID + in.LabelID, "name": in.Name})
			})
		note := " Refused `in_use` (with the number of issues) while any issue uses it, and for a project's last " + k.title + "."
		switch k.kind {
		case "status":
			note += " A project also keeps at least one done status (`last_done`)."
		case "label":
			note = " Issues that carry it lose it."
		}
		add(s, "project_"+k.kind+"_delete", "Delete a "+k.title, "Delete one of a project's "+k.title+"s."+note, changes,
			[]param{orgID, projectID, id},
			func(ctx context.Context, c call, in struct {
				at
				StatusID string `json:"statusId"`
				TypeID   string `json:"typeId"`
				LabelID  string `json:"labelId"`
			}) (any, error) {
				return run(ctx, c, k.del, in.at, map[string]any{k.kind + "Id": in.StatusID + in.TypeID + in.LabelID})
			})
	}
	for _, k := range []struct{ kind, title, cmd string }{
		{"status", "statuses", issues.CmdReorderStatuses},
		{"type", "issue types", issues.CmdReorderTypes},
	} {
		ids := required(param{name: k.kind + "Ids", schema: map[string]any{
			"type": "array", "items": map[string]any{"type": "string"},
			"description": "every " + k.kind + " id of the project, once, in the new order",
		}})
		add(s, "project_"+k.kind+"_reorder", "Reorder "+k.title, "Set the order of a project's "+k.title+": give every id once.", changes,
			[]param{orgID, projectID, ids},
			func(ctx context.Context, c call, in struct {
				at
				StatusIDs []string `json:"statusIds"`
				TypeIDs   []string `json:"typeIds"`
			}) (any, error) {
				order := in.StatusIDs
				if k.kind == "type" {
					order = in.TypeIDs
				}
				return run(ctx, c, k.cmd, in.at, map[string]any{k.kind + "Ids": order})
			})
	}
}
