package settings_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

var root = access.RootActor(org.RootUserID)

func row(l settings.Level, key, value string, locked bool) settings.Row {
	return settings.Row{Level: l, Key: key, Value: json.RawMessage(value), Locked: locked}
}

func TestResolveWalksTheCascade(t *testing.T) {
	def, _ := settings.Lookup(settings.KeyKBEnabled)
	e := settings.Resolve(def, nil, settings.LevelWorkspace)
	if string(e.Value) != "false" || e.State != settings.StateInherited || e.Source != settings.SourceDefault {
		t.Fatalf("default = %+v", e)
	}
	rows := []settings.Row{row(settings.LevelOrg, settings.KeyKBEnabled, "true", false)}
	if e = settings.Resolve(def, rows, settings.LevelWorkspace); string(e.Value) != "true" || e.Source != "org" || e.State != settings.StateInherited {
		t.Fatalf("inherited = %+v", e)
	}
	rows = append(rows, row(settings.LevelWorkspace, settings.KeyKBEnabled, "false", false))
	if e = settings.Resolve(def, rows, settings.LevelWorkspace); string(e.Value) != "false" || e.State != settings.StateOverridden ||
		string(e.Inherited) != "true" || e.InheritedSource != "org" {
		t.Fatalf("overridden = %+v", e)
	}
	// The highest lock wins over every row below it.
	rows = append(rows, row(settings.LevelInstance, settings.KeyKBEnabled, "true", true))
	rows[0].Locked = true
	rows[0].Value = json.RawMessage("false")
	if e = settings.Resolve(def, rows, settings.LevelWorkspace); string(e.Value) != "true" || e.State != settings.StateLocked || e.Source != "instance" {
		t.Fatalf("locked = %+v", e)
	}
	// A level's own lock does not lock it for itself.
	if e = settings.Resolve(def, rows, settings.LevelInstance); e.State != settings.StateOverridden || !e.Locked {
		t.Fatalf("instance = %+v", e)
	}
	// Rows of undeclared levels are ignored.
	root, _ := settings.Lookup(settings.KeyRootAccess)
	if e = settings.Resolve(root, []settings.Row{row(settings.LevelOrg, settings.KeyRootAccess, "false", true)}, settings.LevelOrg); string(e.Value) != "true" {
		t.Fatalf("undeclared level used: %+v", e)
	}
}

type env struct {
	t     *testing.T
	m     *sqlite.Manager
	d     *pipeline.Dispatcher
	r     *settings.CascadeReader
	org   string
	ws    string
	store sqlite.SettingsStore
}

func newEnv(t *testing.T) *env {
	t.Helper()
	m, err := sqlite.Open(context.Background(), t.TempDir(), sqlite.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = m.Close() })
	s := sqlite.NewSettingsStore(m)
	e := &env{t: t, m: m, store: s, r: settings.NewCascadeReader(s),
		d: pipeline.New(m, pipeline.Hooks{Auditor: sqlite.AuditHook{}, Committed: s}, nil)}
	e.org = uuid.NewV7().String()
	raw, err := e.send(root, org.CmdCreateOrg, map[string]any{"orgId": e.org, "name": "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	var res org.CreateOrgResult
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	e.ws = res.Workspaces[0].ID
	return e
}

func (e *env) send(a access.Actor, name string, payload map[string]any) (json.RawMessage, error) {
	b, _ := json.Marshal(payload)
	return e.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: name, Payload: b, Actor: a})
}

func (e *env) set(a access.Actor, level settings.Level, scope, key string, value any) (settings.Effective, error) {
	p := map[string]any{"level": level, "key": key, "value": value}
	if level != settings.LevelInstance {
		p["orgId"] = e.org
	}
	if scope != "" {
		p["scopeId"] = scope
	}
	raw, err := e.send(a, settings.CmdSet, p)
	var out settings.Effective
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return out, err
}

func (e *env) at(level settings.Level, scope, key string, extra map[string]any) map[string]any {
	p := map[string]any{"level": level, "key": key}
	if level != settings.LevelInstance {
		p["orgId"] = e.org
	}
	if scope != "" {
		p["scopeId"] = scope
	}
	for k, v := range extra {
		p[k] = v
	}
	return p
}

func code(err error) pipeline.Code {
	var pe *pipeline.Error
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

func (e *env) kbOn() bool {
	e.t.Helper()
	_, ws, _, err := sqlite.NewOrgStore(e.m).OrgFile(context.Background(), e.org)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, w := range ws {
		if w.ID == e.ws {
			return w.KBEnabled
		}
	}
	e.t.Fatal("workspace missing")
	return false
}

func TestSetClearAndLockThroughDispatch(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	// The first workspace keeps its KB: its own explicit "on".
	if !e.kbOn() {
		t.Fatal("first workspace KB off")
	}
	got, err := e.r.Resolve(ctx, settings.KeyKBEnabled, settings.Scope{OrgID: e.org, WorkspaceID: e.ws})
	if err != nil || got.State != settings.StateOverridden || !got.Bool() {
		t.Fatalf("first workspace = %+v %v", got, err)
	}
	if _, err := e.set(root, settings.LevelWorkspace, e.ws, settings.KeyKBEnabled, false); err != nil {
		t.Fatal(err)
	}
	if e.kbOn() {
		t.Fatal("KB still on after switching it off")
	}

	// Undeclared level and unknown key: validation.
	if _, err := e.set(root, settings.LevelProject, uuid.NewV7().String(), settings.KeyKBEnabled, true); code(err) != pipeline.CodeValidation {
		t.Fatalf("project kb_enabled: %v", err)
	}
	if _, err := e.set(root, settings.LevelOrg, "", settings.KeyRootAccess, false); code(err) != pipeline.CodeValidation {
		t.Fatalf("org root_access: %v", err)
	}
	if _, err := e.set(root, settings.LevelOrg, "", "nope", true); code(err) != pipeline.CodeValidation {
		t.Fatalf("unknown key: %v", err)
	}
	if _, err := e.set(root, settings.LevelOrg, "", settings.KeyKBEnabled, "yes"); code(err) != pipeline.CodeValidation {
		t.Fatalf("bad value: %v", err)
	}

	// Lock at org: the org's value is effective below, and setting below is
	// refused `locked`, as is clearing or unlocking there.
	if _, err := e.set(root, settings.LevelOrg, "", settings.KeyKBEnabled, true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.send(root, settings.CmdLock, e.at(settings.LevelOrg, "", settings.KeyKBEnabled, map[string]any{"locked": true})); err != nil {
		t.Fatal(err)
	}
	if !e.kbOn() {
		t.Fatal("org lock did not make the KB effective")
	}
	if _, err := e.set(root, settings.LevelWorkspace, e.ws, settings.KeyKBEnabled, false); code(err) != pipeline.CodeLocked {
		t.Fatalf("set below lock: %v", err)
	}
	if _, err := e.send(root, settings.CmdClear, e.at(settings.LevelWorkspace, e.ws, settings.KeyKBEnabled, nil)); code(err) != pipeline.CodeLocked {
		t.Fatalf("clear below lock: %v", err)
	}
	ws, err := e.r.Resolve(ctx, settings.KeyKBEnabled, settings.Scope{OrgID: e.org, WorkspaceID: e.ws})
	if err != nil || ws.State != settings.StateLocked || ws.Source != "org" {
		t.Fatalf("workspace under lock = %+v %v", ws, err)
	}

	// Unlock and clear at org: the workspace's own "off" applies again.
	if _, err := e.send(root, settings.CmdClear, e.at(settings.LevelOrg, "", settings.KeyKBEnabled, nil)); err != nil {
		t.Fatal(err)
	}
	if e.kbOn() {
		t.Fatal("workspace override lost after the org lock was cleared")
	}
	if _, err := e.send(root, settings.CmdClear, e.at(settings.LevelWorkspace, e.ws, settings.KeyKBEnabled, nil)); err != nil {
		t.Fatal(err)
	}
	if ws, _ = e.r.Resolve(ctx, settings.KeyKBEnabled, settings.Scope{OrgID: e.org, WorkspaceID: e.ws}); ws.State != settings.StateInherited || ws.Source != settings.SourceDefault {
		t.Fatalf("reverted = %+v", ws)
	}

	// Locking a level that leaves the key unset stores its current value.
	if _, err := e.send(root, settings.CmdLock, e.at(settings.LevelInstance, "", settings.KeyKBEnabled, map[string]any{"locked": true})); err != nil {
		t.Fatal(err)
	}
	if _, err := e.set(root, settings.LevelOrg, "", settings.KeyKBEnabled, true); code(err) != pipeline.CodeLocked {
		t.Fatalf("org below instance lock: %v", err)
	}
	// An instance kb_enabled change reaches the org files after commit.
	if _, err := e.set(root, settings.LevelInstance, "", settings.KeyKBEnabled, true); err != nil {
		t.Fatal(err)
	}
	if !e.kbOn() {
		t.Fatal("instance value not applied to the workspace")
	}
}

func TestSettingsNeedAdmin(t *testing.T) {
	e := newEnv(t)
	editor := access.UserActor("editor").WithGrants([]access.Grant{{OrgID: e.org, Kind: "org", ID: e.org, Role: access.RoleEditor}}, nil)
	admin := access.UserActor("admin").WithGrants([]access.Grant{{OrgID: e.org, Kind: "org", ID: e.org, Role: access.RoleAdmin}}, nil)
	if _, err := e.set(editor, settings.LevelWorkspace, e.ws, settings.KeyKBEnabled, false); code(err) != pipeline.CodeForbidden {
		t.Fatalf("editor: %v", err)
	}
	if _, err := e.set(admin, settings.LevelWorkspace, e.ws, settings.KeyKBEnabled, false); err != nil {
		t.Fatalf("admin: %v", err)
	}
	// Instance settings are root's.
	if _, err := e.set(admin, settings.LevelInstance, "", settings.KeyKBEnabled, false); code(err) == "" {
		t.Fatal("org admin set an instance setting")
	}
	// Editors read settings view-only; the instance level is root's.
	l, err := e.r.List(context.Background(), editor, settings.Scope{OrgID: e.org, WorkspaceID: e.ws})
	if err != nil || l.CanEdit || len(l.Settings) != 6 {
		t.Fatalf("editor list = %+v %v", l, err)
	}
	if _, err := e.r.List(context.Background(), admin, settings.Scope{}); code(err) != pipeline.CodeNotFound {
		t.Fatalf("org admin read instance settings: %v", err)
	}
	if l, err := e.r.List(context.Background(), root, settings.Scope{}); err != nil || !l.CanEdit || len(l.Settings) != 8 {
		t.Fatalf("root instance list = %+v %v", l, err)
	}
}

func TestVersionRetentionIsFixedAtInstance(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	policy, err := e.r.Resolve(ctx, settings.KeyVersionRetention, settings.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if retention, err := settings.VersionRetention(policy); err != nil || retention != 72*time.Hour || policy.Settable {
		t.Fatalf("retention = %v, policy = %+v, error = %v", retention, policy, err)
	}
	if _, err := e.set(root, settings.LevelInstance, "", settings.KeyVersionRetention, 7); code(err) != pipeline.CodeValidation {
		t.Fatalf("changing the fixed policy: %v", err)
	}
	l, err := e.r.List(ctx, root, settings.Scope{OrgID: e.org})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range l.Settings {
		if s.Key == settings.KeyVersionRetention {
			t.Fatal("instance policy appears in organization settings")
		}
	}
}

func TestNewProjectsCopyTheTemplates(t *testing.T) {
	e := newEnv(t)
	tpl := []map[string]string{{"name": "Open", "category": "unstarted"}, {"name": "Shipped", "category": "done"}}
	if _, err := e.set(root, settings.LevelOrg, "", settings.KeyStatusTemplate, tpl); err != nil {
		t.Fatal(err)
	}
	if _, err := e.set(root, settings.LevelWorkspace, e.ws, settings.KeyTypeTemplate, []map[string]string{{"name": "Story"}}); err != nil {
		t.Fatal(err)
	}
	// A template without a done status, or with a repeated name, is refused.
	if _, err := e.set(root, settings.LevelOrg, "", settings.KeyStatusTemplate, []map[string]string{{"name": "A", "category": "started"}}); code(err) != pipeline.CodeValidation {
		t.Fatalf("no done: %v", err)
	}
	if _, err := e.set(root, settings.LevelOrg, "", settings.KeyTypeTemplate, []map[string]string{{"name": "A"}, {"name": "a"}}); code(err) != pipeline.CodeValidation {
		t.Fatalf("duplicate: %v", err)
	}
	raw, err := e.send(root, issues.CmdCreateProject, map[string]any{"orgId": e.org, "projectId": uuid.NewV7().String(), "workspaceId": e.ws, "name": "Build", "keyPrefix": "BLD"})
	if err != nil {
		t.Fatal(err)
	}
	var p issues.ProjectResult
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range p.Statuses {
		names = append(names, s.Name+"/"+s.Category)
	}
	if strings.Join(names, ",") != "Open/unstarted,Shipped/done" || len(p.Types) != 1 || p.Types[0].Name != "Story" {
		t.Fatalf("project = %v %+v", names, p.Types)
	}
	// Changing the template leaves the project's own copies alone.
	if _, err := e.send(root, settings.CmdClear, e.at(settings.LevelOrg, "", settings.KeyStatusTemplate, nil)); err != nil {
		t.Fatal(err)
	}
	l, ok, err := issues.NewReader(sqlite.NewIssuesStore(e.m)).Issues(context.Background(), root, e.org, p.ID, issues.ListQuery{}, "", 10)
	if err != nil || !ok || len(l.Statuses) != 2 {
		t.Fatalf("after template change = %+v %v %v", l.Statuses, ok, err)
	}
}

func TestRootAccessOffLimitsRoot(t *testing.T) {
	e := newEnv(t)
	if _, err := e.set(root, settings.LevelInstance, "", settings.KeyRootAccess, false); err != nil {
		t.Fatal(err)
	}
	a, err := org.NewReader(sqlite.NewOrgStore(e.m)).ActorFor(context.Background(), org.RootUserID, access.KindUser, "")
	if err != nil {
		t.Fatal(err)
	}
	if !a.Root || !a.RootLimited {
		t.Fatalf("actor = %+v", a)
	}
	ws := access.Target{Kind: "workspace", ID: e.ws, OrgID: e.org}
	if access.CanRead(a, ws) || access.RoleOn(a, access.Target{Kind: "org", ID: e.org, OrgID: e.org}) != access.RoleNone {
		t.Fatal("root kept its bypass")
	}
	if access.RoleOn(a, access.Target{Kind: "instance"}) != access.RoleAdmin || !access.ManagesAccounts(a) ||
		!access.Visible(a, access.Target{Kind: "org", ID: e.org, OrgID: e.org}) {
		t.Fatal("root lost instance administration")
	}
	// Root turns it back on.
	if _, err := e.set(a, settings.LevelInstance, "", settings.KeyRootAccess, true); err != nil {
		t.Fatal(err)
	}
	if a, _ = org.NewReader(sqlite.NewOrgStore(e.m)).ActorFor(context.Background(), org.RootUserID, access.KindUser, ""); a.RootLimited {
		t.Fatal("still limited")
	}
}
