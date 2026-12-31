package mcp

import (
	"context"
	"encoding/json"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

// settings_*: the settings cascade (AD-6). Reads resolve every key
// at one level with its provenance; writes set, clear or lock a key at one
// level, refused `locked` below a lock and `validation` at a level the key
// is not declared for.

const settingsHelp = "Settings resolve instance > org > workspace > project: the highest lock wins, otherwise the " +
	"nearest level that sets the key, otherwise the default. A logo is local to one level, takes its own uploaded asset ID and cannot be locked. Project logos require allow_project_logos at the parent. "

type settingsAt struct {
	OrgID   string         `json:"orgId"`
	Level   settings.Level `json:"level"`
	ScopeID string         `json:"scopeId"`
	Key     string         `json:"key"`
}

func (in settingsAt) payload() map[string]any {
	p := map[string]any{"level": in.Level, "key": in.Key}
	if in.Level != settings.LevelInstance {
		p["orgId"] = in.OrgID
	}
	if in.ScopeID != "" && in.Level != settings.LevelOrg {
		p["scopeId"] = in.ScopeID
	}
	return p
}

func (a *adapter) addSettingsTools(s *sdk.Server) {
	if a.settings == nil {
		return
	}
	levels := []string{"instance", "org", "workspace", "project"}
	where := []param{
		text("orgId", "organization id, from org_list; omit only for the instance level"),
		required(enum("level", "instance, org, workspace or project", levels)),
		text("scopeId", "the workspace or project id; omit for the instance and org levels"),
		required(text("key", "setting key, from settings_read")),
	}
	add(s, "settings_read", "Read settings", settingsHelp+"Read every setting at one level: its effective value, "+
		"state (inherited, overridden or locked), the level it comes from, whether this level locks it, and "+
		"whether the caller can edit the level and the key may be set here. Instance version retention is read-only. Give orgId for an organization, plus workspaceId or projectId for one of its containers; "+
		"give nothing for the instance (root only).", reads,
		[]param{text("orgId", "organization id, from org_list"), text("workspaceId", "workspace id"), text("projectId", "project id")},
		func(ctx context.Context, c call, in struct {
			OrgID       string `json:"orgId"`
			WorkspaceID string `json:"workspaceId"`
			ProjectID   string `json:"projectId"`
		}) (any, error) {
			if in.OrgID == "" && (in.WorkspaceID != "" || in.ProjectID != "") {
				return nil, badArguments("orgId is required with workspaceId or projectId")
			}
			return a.settings.List(ctx, c.token.Actor(c.client, c.agent),
				settings.Scope{OrgID: in.OrgID, WorkspaceID: in.WorkspaceID, ProjectID: in.ProjectID})
		})
	add(s, "settings_set", "Set a setting", settingsHelp+"Set a key at one level you administer. Refused `locked` "+
		"when a level above locks it, `validation` at a level the key cannot be set at.", changes,
		append(append([]param{}, where...), required(param{name: "value", schema: map[string]any{
			"description": "the new value, in the key's type (settings_read shows the current one). For theme, replace the whole object: " +
				"optional preset (nucleus, deeper, graphite, ink, obsidian, slate, warm-charcoal), optional light and dark objects " +
				"with accent (#RRGGBB), font (system, inter, source-sans-3, ibm-plex-mono), density (airy, compact), " +
				"radius (integer 0–32), cover and background (uploaded theme asset IDs)."}})),
		func(ctx context.Context, c call, in struct {
			settingsAt
			Value json.RawMessage `json:"value"`
		}) (any, error) {
			p := in.payload()
			p["value"] = in.Value
			return a.setting(ctx, c, settings.CmdSet, p)
		})
	add(s, "settings_clear", "Revert a setting to inherited", settingsHelp+"Remove a level's own value (and its lock), "+
		"so the level inherits again.", changes, where,
		func(ctx context.Context, c call, in settingsAt) (any, error) {
			return a.setting(ctx, c, settings.CmdClear, in.payload())
		})
	add(s, "settings_lock", "Lock or unlock a setting", settingsHelp+"Lock a key at a level you administer so no "+
		"level below can override it (its current value becomes effective below), or unlock it. Only the level "+
		"that set a lock unlocks it.", changes,
		append(append([]param{}, where...), required(boolean("locked", "true to lock, false to unlock"))),
		func(ctx context.Context, c call, in struct {
			settingsAt
			Locked bool `json:"locked"`
		}) (any, error) {
			p := in.payload()
			p["locked"] = in.Locked
			return a.setting(ctx, c, settings.CmdLock, p)
		})
}

func (a *adapter) setting(ctx context.Context, c call, name string, payload map[string]any) (any, error) {
	var out settings.Effective
	if err := a.dispatch(ctx, c, name, payload, &out); err != nil {
		return nil, err
	}
	return out, nil
}
