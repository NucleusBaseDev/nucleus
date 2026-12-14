package mcp_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/settings"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestThemeHTTPAndMCP(t *testing.T) {
	f := newFixture(t)
	actors := f.actors()
	a := actors[0]
	call := func(name string, args map[string]any) *sdk.CallToolResult {
		t.Helper()
		res, err := a.mcp.CallTool(context.Background(), &sdk.CallToolParams{Name: name, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s: %+v %v", name, res, err)
		}
		return res
	}
	check := func(list settings.Settings, source string, state settings.State, value string) {
		t.Helper()
		for _, s := range list.Settings {
			if s.Key == settings.KeyTheme {
				if s.Source != source || s.State != state || string(s.Value) != value {
					t.Fatalf("theme: %+v %s", s, s.Value)
				}
				return
			}
		}
		t.Fatal("theme missing")
	}
	org := map[string]any{"orgId": f.org, "level": "org", "key": "theme", "value": map[string]string{"preset": "ink"}}
	if status, body := f.post(actors[3], settings.CmdSet, org); status != 403 {
		t.Fatalf("editor changed theme: %d %s", status, body)
	}
	instance := map[string]any{"level": "instance", "key": "theme", "value": map[string]string{"preset": "deeper"}}
	call("settings_set", instance)
	delete(instance, "value")
	call("settings_clear", instance)
	check(structured[settings.Settings](t, call("settings_read", map[string]any{})), "default", settings.StateInherited, "{}")
	if status, body := f.post(a, settings.CmdSet, org); status != 200 {
		t.Fatalf("set: %d %s", status, body)
	}
	read := func() settings.Settings {
		return structured[settings.Settings](t, call("settings_read", map[string]any{"orgId": f.org, "projectId": f.project}))
	}
	check(read(), "org", settings.StateInherited, `{"preset":"ink"}`)
	ws := map[string]any{"orgId": f.org, "level": "workspace", "scopeId": f.ws, "key": "theme", "value": map[string]string{"preset": "slate"}}
	call("settings_set", ws)
	delete(ws, "value")
	ws["locked"] = true
	call("settings_lock", ws)
	status, body := f.get(a, "/api/v1/settings?orgId="+f.org+"&projectId="+f.project)
	var list settings.Settings
	if status != 200 || json.Unmarshal(body, &list) != nil {
		t.Fatalf("read: %d %s", status, body)
	}
	check(list, "workspace", settings.StateLocked, `{"preset":"slate"}`)
	project := map[string]any{"orgId": f.org, "level": "project", "scopeId": f.project, "key": "theme", "value": map[string]string{"preset": "ink"}}
	if status, body := f.post(a, settings.CmdSet, project); status != 423 {
		t.Fatalf("project below lock: %d %s", status, body)
	}
	refused, err := a.mcp.CallTool(context.Background(), &sdk.CallToolParams{Name: "settings_set", Arguments: project})
	if err != nil {
		t.Fatal(err)
	}
	if got, msg := gotTool(refused); got != "locked" {
		t.Fatalf("project below lock: %s %s", got, msg)
	}
	delete(ws, "locked")
	call("settings_clear", ws)
	check(read(), "org", settings.StateInherited, `{"preset":"ink"}`)
	call("settings_set", project)
	check(read(), "project", settings.StateOverridden, `{"preset":"ink"}`)
}
