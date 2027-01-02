package mcp

import (
	"context"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// project_status_*, project_type_*, project_label_*: a project's statuses,
// issue types and labels (FR-44, FR-45). Admins of the project only. Ids come
// from issue_list; each answer is the project with its statuses, types and
// labels.

// at is the project a catalog tool changes.
type at struct {
	OrgID     string `json:"orgId"`
	ProjectID string `json:"projectId"`
}

func (a *adapter) catalogCommand(ctx context.Context, c call, cmd string, in at, payload map[string]any) (any, error) {
	payload["orgId"], payload["projectId"] = in.OrgID, in.ProjectID
	var out issues.ProjectResult
	if err := a.dispatch(ctx, c, cmd, payload, &out); err != nil {
		return nil, err
	}
	return out, nil
}

var catalogNameParam = required(text("name", "the name, unique in the project (case ignored), up to 30 characters"))

func newEntryIDParam(kind string) param {
	return text(kind+"Id", "optional UUIDv7 for the new "+kind+": repeating the call with it creates nothing new")
}

// catalogKind is a kind of catalog entry, which has the same tools as the
// other kinds. reorder is "" for labels, which have no order.
type catalogKind struct{ kind, title, plural, rename, del, reorder string }

func (k catalogKind) idParam() param {
	return required(text(k.kind+"Id", k.title+" id, from issue_list"))
}

func (a *adapter) addCatalogTools(s *sdk.Server) {
	a.addStatusCreateTool(s)
	a.addTypeCreateTool(s)
	a.addLabelCreateTool(s)
	a.addStatusWaitsTool(s)
	for _, k := range []catalogKind{
		{"status", "status", "statuses", issues.CmdRenameStatus, issues.CmdDeleteStatus, issues.CmdReorderStatuses},
		{"type", "issue type", "issue types", issues.CmdRenameType, issues.CmdDeleteType, issues.CmdReorderTypes},
		{"label", "label", "", issues.CmdRenameLabel, issues.CmdDeleteLabel, ""},
	} {
		a.addCatalogRenameTool(s, k)
		a.addCatalogDeleteTool(s, k)
		if k.reorder != "" {
			a.addCatalogReorderTool(s, k)
		}
	}
}

func (a *adapter) addStatusCreateTool(s *sdk.Server) {
	add(s, "project_status_create", "Add a status", "Add a status at the end of a project's order. Its category "+
		"(backlog, unstarted, started or done) gives its colour and icon, and done statuses count as closed.", adds,
		[]param{orgIDParam, projectIDParam, catalogNameParam, required(enum("category", "backlog, unstarted, started or done", issues.Categories)), newEntryIDParam("status")},
		func(ctx context.Context, c call, in struct {
			at
			Name     string `json:"name"`
			Category string `json:"category"`
			StatusID string `json:"statusId"`
		}) (any, error) {
			return a.catalogCommand(ctx, c, issues.CmdCreateStatus, in.at, map[string]any{"statusId": entityID(in.StatusID), "name": in.Name, "category": in.Category})
		})
}

func (a *adapter) addStatusWaitsTool(s *sdk.Server) {
	add(s, "project_status_set_waits", "Set whether a status waits for a person", "Turn the switch \"Waits for a person\" of a project's "+
		"status on or off. It is off until an admin turns it on. While it is on, Today shows the issues in this status under Needs you: to "+
		"their assignee, or to everyone who can edit the project when they have none. A done status can't have it.", changes,
		[]param{orgIDParam, projectIDParam, required(text("statusId", "status id, from issue_list")),
			required(boolean("waitsForPerson", "true if an issue in this status waits for a person"))},
		func(ctx context.Context, c call, in struct {
			at
			StatusID       string `json:"statusId"`
			WaitsForPerson *bool  `json:"waitsForPerson"`
		}) (any, error) {
			return a.catalogCommand(ctx, c, issues.CmdSetStatusWaits, in.at, map[string]any{"statusId": in.StatusID, "waitsForPerson": in.WaitsForPerson})
		})
}

func (a *adapter) addTypeCreateTool(s *sdk.Server) {
	add(s, "project_type_create", "Add an issue type", "Add an issue type at the end of a project's order.", adds,
		[]param{orgIDParam, projectIDParam, catalogNameParam, newEntryIDParam("type")},
		func(ctx context.Context, c call, in struct {
			at
			Name   string `json:"name"`
			TypeID string `json:"typeId"`
		}) (any, error) {
			return a.catalogCommand(ctx, c, issues.CmdCreateType, in.at, map[string]any{"typeId": entityID(in.TypeID), "name": in.Name})
		})
}

func (a *adapter) addLabelCreateTool(s *sdk.Server) {
	add(s, "project_label_create", "Add a label", "Add a label to a project, with one of eight colours.", adds,
		[]param{orgIDParam, projectIDParam, catalogNameParam, required(enum("color", "the label's colour", issues.LabelColors)), newEntryIDParam("label")},
		func(ctx context.Context, c call, in struct {
			at
			Name    string `json:"name"`
			Color   string `json:"color"`
			LabelID string `json:"labelId"`
		}) (any, error) {
			return a.catalogCommand(ctx, c, issues.CmdCreateLabel, in.at, map[string]any{"labelId": entityID(in.LabelID), "name": in.Name, "color": in.Color})
		})
}

func (a *adapter) addCatalogRenameTool(s *sdk.Server, k catalogKind) {
	add(s, "project_"+k.kind+"_rename", "Rename a "+k.title, "Rename one of a project's "+k.title+"s. Issues keep it.", changes,
		[]param{orgIDParam, projectIDParam, k.idParam(), catalogNameParam},
		func(ctx context.Context, c call, in struct {
			at
			StatusID string `json:"statusId"`
			TypeID   string `json:"typeId"`
			LabelID  string `json:"labelId"`
			Name     string `json:"name"`
		}) (any, error) {
			return a.catalogCommand(ctx, c, k.rename, in.at, map[string]any{k.kind + "Id": in.StatusID + in.TypeID + in.LabelID, "name": in.Name})
		})
}

func (a *adapter) addCatalogDeleteTool(s *sdk.Server, k catalogKind) {
	note := " With `moveTo`, all its issues, trashed ones too, move to that " + k.title + " in the same step, and each issue's history shows it. " +
		"Without it, refused `in_use` while any issue uses it, with how many (`issues`) and how many of them are in the trash (`trashed`). " +
		"Also refused for a project's last " + k.title + " (`last`)."
	params := []param{orgIDParam, projectIDParam, k.idParam()}
	switch k.kind {
	case "status":
		note += " A project also keeps at least one done status (`last_done`). Moving to a done status ends the claims on the issues."
	case "label":
		note = " Issues that carry it lose it."
	}
	if k.kind != "label" {
		params = append(params, text("moveTo", "the id of another "+k.title+" of the project, from issue_list, that takes its issues"))
	}
	add(s, "project_"+k.kind+"_delete", "Delete a "+k.title, "Delete one of a project's "+k.title+"s."+note, changes, params,
		func(ctx context.Context, c call, in struct {
			at
			StatusID string `json:"statusId"`
			TypeID   string `json:"typeId"`
			LabelID  string `json:"labelId"`
			MoveTo   string `json:"moveTo"`
		}) (any, error) {
			payload := map[string]any{k.kind + "Id": in.StatusID + in.TypeID + in.LabelID}
			if in.MoveTo != "" {
				payload["moveTo"] = in.MoveTo
			}
			return a.catalogCommand(ctx, c, k.del, in.at, payload)
		})
}

func (a *adapter) addCatalogReorderTool(s *sdk.Server, k catalogKind) {
	ids := required(param{name: k.kind + "Ids", schema: map[string]any{
		"type": "array", "items": map[string]any{"type": "string"},
		"description": "every " + k.kind + " id of the project, once, in the new order",
	}})
	add(s, "project_"+k.kind+"_reorder", "Reorder "+k.plural, "Set the order of a project's "+k.plural+": give every id once.", changes,
		[]param{orgIDParam, projectIDParam, ids},
		func(ctx context.Context, c call, in struct {
			at
			StatusIDs []string `json:"statusIds"`
			TypeIDs   []string `json:"typeIds"`
		}) (any, error) {
			order := in.StatusIDs
			if k.kind == "type" {
				order = in.TypeIDs
			}
			return a.catalogCommand(ctx, c, k.reorder, in.at, map[string]any{k.kind + "Ids": order})
		})
}
