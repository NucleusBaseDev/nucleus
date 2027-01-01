package issues_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// define adds a custom attribute at the org level (ws "") or a workspace's.
func (e *env) define(ws, name, typ string, options ...string) (string, error) {
	aid := id()
	payload := map[string]any{"attributeId": aid, "name": name, "type": typ}
	if ws != "" {
		payload["workspaceId"] = ws
	}
	if len(options) > 0 {
		payload["options"] = options
	}
	_, err := e.dispatch(issues.CmdDefineAttribute, payload)
	return aid, err
}

func (e *env) mustDefine(ws, name, typ string, options ...string) string {
	e.t.Helper()
	aid, err := e.define(ws, name, typ, options...)
	if err != nil {
		e.t.Fatalf("define %s: %v", name, err)
	}
	return aid
}

func (e *env) setAttr(issueID, attr string, value any) (issues.Issue, error) {
	raw, err := e.dispatch(issues.CmdSetAttribute, map[string]any{"issueId": issueID, "attribute": attr, "value": value})
	if err != nil {
		return issues.Issue{}, err
	}
	return decodeIssue(e.t, raw), nil
}

func (e *env) mustSetAttr(issueID, attr string, value any) issues.Issue {
	e.t.Helper()
	i, err := e.setAttr(issueID, attr, value)
	if err != nil {
		e.t.Fatalf("set %s: %v", attr, err)
	}
	return i
}

// valueCount is how many issues, trashed ones too, hold a value of the attribute.
func (e *env) valueCount(attrID string) (n int) {
	e.t.Helper()
	if err := e.m.Read(context.Background(), pipeline.OrgFile(e.org), func(q sqlite.Querier) error {
		return q.QueryRowContext(context.Background(), `SELECT count(*) FROM issue_attr WHERE attr_id = ?`, attrID).Scan(&n)
	}); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// TestAttributeDefinitions: names unique across the levels that meet, the
// cap of 20 per project, and the roles.
func TestAttributeDefinitions(t *testing.T) {
	e := newEnv(t)
	team := e.mustDefine("", "Team", issues.AttrTypeText)
	// A workspace reusing an org attribute's name, case ignored.
	_, err := e.define(e.ws, "team", issues.AttrTypeText)
	_ = reason(t, err, pipeline.CodeValidation, "name_taken")
	// A workspace's "Area" keeps the org from defining one.
	e.mustDefine(e.ws, "Area", issues.AttrTypeText)
	_, err = e.define("", "AREA", issues.AttrTypeText)
	_ = reason(t, err, pipeline.CodeValidation, "name_taken")

	for _, bad := range []struct {
		name, typ string
		opts      []string
		reason    string
	}{
		{"", issues.AttrTypeText, nil, "name_empty"},
		{"This name is far too long for it", issues.AttrTypeText, nil, "name_long"},
		{"Kind", "colour", nil, "attribute_type"},
		{"Size", issues.AttrTypeSelect, nil, "options"},
		{"Size", issues.AttrTypeSelect, []string{"S", "s"}, "options"},
		{"Size", issues.AttrTypeText, []string{"S"}, "options"},
	} {
		_, err := e.define("", bad.name, bad.typ, bad.opts...)
		_ = reason(t, err, pipeline.CodeValidation, bad.reason)
	}

	// 20 apply to the workspace's projects (Team, Area and 18 more); the
	// 21st is refused, at either level.
	for n := 0; n < 18; n++ {
		e.mustDefine("", fmt.Sprintf("Field %d", n), issues.AttrTypeNumber)
	}
	_, err = e.define(e.ws, "One more", issues.AttrTypeText)
	_ = reason(t, err, pipeline.CodeConflict, "limit")
	_, err = e.define("", "One more", issues.AttrTypeText)
	_ = reason(t, err, pipeline.CodeConflict, "limit")
	l, ok, err := e.r.Attributes(context.Background(), root, e.org, e.ws)
	if err != nil || !ok || len(l.Attributes) != 20 || l.Used != 20 || l.Limit != 20 || l.Attributes[0].ID != team {
		t.Fatalf("list = %d used %d, %v %v", len(l.Attributes), l.Used, ok, err)
	}

	// Rename: unique too; another level's attribute is not found.
	_, err = e.dispatch(issues.CmdRenameAttribute, map[string]any{"attributeId": team, "name": "area"})
	_ = reason(t, err, pipeline.CodeValidation, "name_taken")
	e.must(issues.CmdRenameAttribute, map[string]any{"attributeId": team, "name": "Squad"})
	_, err = e.dispatch(issues.CmdRenameAttribute, map[string]any{"workspaceId": e.ws, "attributeId": team, "name": "X"})
	_ = code(t, err, pipeline.CodeNotFound)

	// Admin only, at the level.
	for _, name := range []string{issues.CmdDefineAttribute, issues.CmdRenameAttribute, issues.CmdSetAttributeOptions, issues.CmdDeleteAttribute} {
		if r, _ := pipeline.Lookup(name); r.MinRole != access.RoleAdmin {
			t.Errorf("%s role = %v", name, r.MinRole)
		}
	}
	ed := editorOn(e.org, e.user("ed", "org", e.org), access.RoleEditor)
	_, err = e.dispatchAs(id(), issues.CmdDeleteAttribute, map[string]any{"orgId": e.org, "attributeId": team}, ed)
	_ = code(t, err, pipeline.CodeForbidden)
}

// TestAttributeValues: every type's checks, and the activity.
func TestAttributeValues(t *testing.T) {
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	e.mustDefine("", "Notes", issues.AttrTypeText)
	e.mustDefine("", "Points", issues.AttrTypeNumber)
	size := e.mustDefine(e.ws, "Size", issues.AttrTypeSelect, "S", "M", "L")
	e.mustDefine("", "Ship", issues.AttrTypeDate)
	e.mustDefine("", "Owner", issues.AttrTypeUser)
	member := e.user("arjun", "project", p.ID)

	// Every issue of the workspace's projects offers the five.
	if v := e.byKey(i.Key); len(v.Attributes) != 5 || v.Attributes[4].Name != "Size" {
		t.Fatalf("applicable = %+v", v.Attributes)
	}
	got, err := e.setAttr(i.ID, "notes", "  Ready soon ")
	if err != nil || got.Custom["Notes"] != "Ready soon" || got.Revision != i.Revision+1 {
		t.Fatalf("text = %+v, %v", got.Custom, err)
	}
	e.mustSetAttr(i.ID, "Points", 3.5)
	e.mustSetAttr(i.ID, "Points", "8")
	e.mustSetAttr(i.ID, size, "m")
	e.mustSetAttr(i.ID, "Ship", "2026-12-31")
	got, err = e.setAttr(i.ID, "Owner", "Arjun")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(got.Custom) != fmt.Sprintf("map[Notes:Ready soon Owner:%s Points:8 Ship:2026-12-31 Size:M]", member) {
		t.Fatalf("custom = %v", got.Custom)
	}
	for _, bad := range []struct {
		attr  string
		value any
	}{
		{"Points", "abc"}, {"Points", "0x1p3"}, {"Points", "1_0"}, {"Points", "Inf"}, {"Points", true}, {"Size", "XL"}, {"Ship", "31/12/2026"}, {"Ship", "2026-02-30"},
		{"Owner", "nobody"}, {"Notes", string(make([]byte, 501))}, {"Notes", 5},
	} {
		_, err := e.setAttr(i.ID, bad.attr, bad.value)
		pe := reason(t, err, pipeline.CodeValidation, "attribute_value")
		if pe.Details["attribute"] == nil || pe.Details["type"] == nil {
			t.Errorf("%s: details = %+v", bad.attr, pe.Details)
		}
	}
	_, err = e.setAttr(i.ID, "Nope", "x")
	_ = reason(t, err, pipeline.CodeValidation, "attribute")

	// The activity names the attribute.
	hr := history.NewReader(sqlite.NewHistoryStore(e.m))
	feed, _, _ := hr.Activity(context.Background(), root, e.org, e.ws, history.ActivityFilter{}, "", 1)
	if fmt.Sprint(feed.Entries[0].ChangedFields) != "[custom:Owner]" {
		t.Fatalf("feed = %+v", feed.Entries[0].ChangedFields)
	}
}

// TestAttributeValuesVersioned: saving a version keeps the values; restoring
// it puts them back.
func TestAttributeValuesVersioned(t *testing.T) {
	e := withHistory(newEnv(t))
	i := e.issue(e.project("Build", "BLD").ID, "Paint")
	e.mustDefine("", "Notes", issues.AttrTypeText)
	e.mustDefine("", "Points", issues.AttrTypeNumber)
	e.mustDefine(e.ws, "Size", issues.AttrTypeSelect, "S", "M", "L")
	e.mustSetAttr(i.ID, "Notes", "Ready soon")
	e.mustSetAttr(i.ID, "Points", 8)
	e.mustSetAttr(i.ID, "Size", "M")
	raw := e.must(history.CmdSaveVersion, map[string]any{"itemKind": "issue", "itemId": i.ID})
	var saved struct {
		Version struct{ ID string } `json:"version"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	e.mustSetAttr(i.ID, "Points", nil)
	e.mustSetAttr(i.ID, "Size", "")
	e.mustSetAttr(i.ID, "Notes", "Changed")
	if c := e.byKey(i.Key).Issue.Custom; c["Points"] != nil || c["Size"] != nil {
		t.Fatalf("cleared = %v", c)
	}
	if _, err := e.dispatch(history.CmdRestoreVersion, map[string]any{"itemKind": "issue", "itemId": i.ID, "versionId": saved.Version.ID,
		"baseRevision": e.byKey(i.Key).Issue.Revision}); err != nil {
		t.Fatal(err)
	}
	if c := e.byKey(i.Key).Issue.Custom; c["Points"] != 8.0 || c["Size"] != "M" || c["Notes"] != "Ready soon" {
		t.Fatalf("restored = %v", c)
	}
}

// TestAttributeValuesFollowTheDefinition: an option respelled keeps its
// values, in the new spelling; options no longer listed drop theirs.
func TestAttributeValuesFollowTheDefinition(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	size := e.mustDefine(e.ws, "Size", issues.AttrTypeSelect, "S", "M", "L")
	e.mustSetAttr(i.ID, "Size", "M")
	e.must(issues.CmdSetAttributeOptions, map[string]any{"workspaceId": e.ws, "attributeId": size, "options": []string{"S", "m", "L"}})
	if c := e.byKey(i.Key).Issue.Custom; c["Size"] != "m" {
		t.Fatalf("after respelling = %v", c)
	}
	e.must(issues.CmdSetAttributeOptions, map[string]any{"workspaceId": e.ws, "attributeId": size, "options": []string{"S", "L"}})
	if c := e.byKey(i.Key).Issue.Custom; c["Size"] != nil {
		t.Fatalf("after options = %v", c)
	}
	// Deleting a definition removes its values everywhere: two issues hold
	// valid values when it goes.
	j := e.issue(p.ID, "Sand")
	e.mustSetAttr(i.ID, "Size", "L")
	e.mustSetAttr(j.ID, "Size", "S")
	if n := e.valueCount(size); n != 2 {
		t.Fatalf("%d values before delete, want 2", n)
	}
	e.must(issues.CmdDeleteAttribute, map[string]any{"workspaceId": e.ws, "attributeId": size})
	for _, d := range e.byKey(i.Key).Attributes {
		if d.ID == size {
			t.Fatal("deleted attribute still applies")
		}
	}
	if n := e.valueCount(size); n != 0 {
		t.Fatalf("%d values left", n)
	}
	for _, key := range []string{i.Key, j.Key} {
		if c := e.byKey(key).Issue.Custom; c["Size"] != nil {
			t.Fatalf("%s still has Size: %v", key, c)
		}
	}
}

// Someone whose account is deactivated keeps the issues that name them, and
// can't be named again: not by a write, and not by restoring a version.
func TestDeactivatedPersonInVersionsAndAttributes(t *testing.T) {
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	i, other := e.issue(p.ID, "Paint"), e.issue(p.ID, "Varnish")
	e.mustDefine("", "Owner", issues.AttrTypeUser)
	dana := e.user("dana", "project", p.ID)
	e.mustSetAttr(i.ID, "Owner", "dana")
	e.must(issues.CmdSetAssignee, map[string]any{"issueId": i.ID, "assigneeId": dana})
	var saved struct {
		Version struct{ ID string } `json:"version"`
	}
	if err := json.Unmarshal(e.must(history.CmdSaveVersion, map[string]any{"itemKind": "issue", "itemId": i.ID}), &saved); err != nil {
		t.Fatal(err)
	}
	e.instanceExec(`UPDATE users SET deactivated_at = '2026-12-01T00:00:00.000000000Z' WHERE user_id = ?`, dana)

	_, err := e.setAttr(other.ID, "Owner", "dana")
	_ = reason(t, err, pipeline.CodeValidation, "attribute_value")
	e.must(issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": "Paint the door"})
	if v := e.byKey(i.Key).Issue; v.Title != "Paint the door" || v.Custom["Owner"] != dana || v.AssigneeID != dana {
		t.Fatalf("after another change = %+v", v)
	}

	e.mustSetAttr(i.ID, "Owner", "")
	e.must(issues.CmdSetAssignee, map[string]any{"issueId": i.ID, "assignee": ""})
	var restored struct {
		Skipped []history.Skipped `json:"skipped"`
	}
	if err := json.Unmarshal(e.must(history.CmdRestoreVersion, map[string]any{"itemKind": "issue", "itemId": i.ID, "versionId": saved.Version.ID,
		"baseRevision": e.byKey(i.Key).Issue.Revision}), &restored); err != nil {
		t.Fatal(err)
	}
	if v := e.byKey(i.Key).Issue; len(restored.Skipped) != 2 || v.Title != "Paint" || v.AssigneeID != "" || v.Custom["Owner"] != nil {
		t.Fatalf("restored = %+v, skipped %+v", v, restored.Skipped)
	}
}
