package issues_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// told writes recorded values shortly: "status: Todo > Done; labels: +a -b".
// "-" is no value and "?" one that is withheld.
func told(changes []pipeline.FieldChange) string {
	value := func(v *pipeline.FieldValue) string {
		switch {
		case v == nil:
			return "-"
		case v.Withheld:
			return "?" + v.Text + v.Key + v.ID
		case v.Key != "":
			return v.Key + " " + v.Text
		}
		return v.Text
	}
	parts := make([]string, len(changes))
	for k, c := range changes {
		if len(c.Added)+len(c.Removed) == 0 {
			parts[k] = fmt.Sprintf("%s: %s > %s", c.Field, value(c.From), value(c.To))
			continue
		}
		parts[k] = c.Field + ":"
		for _, s := range c.Added {
			parts[k] += " +" + s
		}
		for _, s := range c.Removed {
			parts[k] += " -" + s
		}
	}
	return strings.Join(parts, "; ")
}

// values is what the issue's events tell, oldest first. It checks that
// the workspace activity tells the same.
func (e *env) values(a access.Actor, issueID string) []string {
	e.t.Helper()
	var out []string
	for _, x := range e.timeline(a, issueID, "", 200).Entries {
		out = append(out, told(x.Changes))
	}
	list, ok, err := history.NewReader(sqlite.NewHistoryStore(e.m)).Activity(context.Background(), a, e.org, e.ws, history.ActivityFilter{ItemKind: issues.KindIssue}, "", 100)
	if err != nil || !ok {
		e.t.Fatalf("activity: %v %v", ok, err)
	}
	k := len(out)
	for _, x := range list.Entries {
		if x.ItemID != issueID {
			continue
		}
		if k--; k < 0 || told(x.Changes) != out[k] {
			e.t.Fatalf("the feed tells %q; the timeline %q", told(x.Changes), out)
		}
	}
	return out
}

func (e *env) last(issueID string) string {
	e.t.Helper()
	all := e.values(root, issueID)
	return all[len(all)-1]
}

func TestValuesOfEachField(t *testing.T) {
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	first, second, i := e.issue(p.ID, "First"), e.issue(p.ID, "Second"), e.issue(p.ID, "Paint")
	meera, arjun := e.user("meera", "org", e.org), e.user("arjun", "org", e.org)
	for _, name := range []string{"flaky", "slow"} {
		e.must(issues.CmdCreateLabel, map[string]any{"projectId": p.ID, "labelId": id(), "name": name, "color": "red"})
	}
	e.mustDefine("", "Team", issues.AttrTypeText)
	e.mustDefine("", "Size", issues.AttrTypeNumber)
	e.mustDefine("", "Tester", issues.AttrTypeUser)
	custom := func(name string, v any) map[string]any { return map[string]any{"attribute": name, "value": v} }
	for _, tc := range []struct {
		command string
		payload map[string]any
		want    string
	}{
		{issues.CmdSetStatus, map[string]any{"status": p.Statuses[2].Name}, "status: " + e.statusName(p, i.StatusID) + " > " + p.Statuses[2].Name},
		{issues.CmdSetPriority, map[string]any{"priority": "high"}, "priority: none > high"},
		{issues.CmdSetType, map[string]any{"type": p.Types[1].Name}, "type: " + p.Types[0].Name + " > " + p.Types[1].Name},
		{issues.CmdSetTitle, map[string]any{"title": "Paint it"}, "title: Paint > Paint it"},
		{issues.CmdSetAssignee, map[string]any{"assigneeId": meera}, "assignee: - > meera"},
		{issues.CmdSetAssignee, map[string]any{"assigneeId": arjun}, "assignee: meera > arjun"},
		{issues.CmdSetAssignee, map[string]any{}, "assignee: arjun > -"},
		{issues.CmdSetDueDate, map[string]any{"dueDate": "2027-02-01"}, "dueDate: - > 2027-02-01"},
		{issues.CmdSetDueDate, map[string]any{"dueDate": ""}, "dueDate: 2027-02-01 > -"},
		{issues.CmdChangeLabels, map[string]any{"add": []string{"flaky"}}, "labels: +flaky"},
		{issues.CmdChangeLabels, map[string]any{"add": []string{"slow"}, "remove": []string{"flaky"}}, "labels: +slow -flaky"},
		{issues.CmdSetParent, map[string]any{"parent": first.Key}, "parent: - > BLD-1 First"},
		{issues.CmdSetParent, map[string]any{"parent": second.Key}, "parent: BLD-1 First > BLD-2 Second"},
		{issues.CmdSetParent, map[string]any{}, "parent: BLD-2 Second > -"},
		{issues.CmdSetAttribute, custom("Team", "Core"), "custom:Team: - > Core"},
		{issues.CmdSetAttribute, custom("Team", nil), "custom:Team: Core > -"},
		{issues.CmdSetAttribute, custom("Size", 2.5), "custom:Size: - > 2.5"},
		{issues.CmdSetAttribute, custom("Tester", "meera"), "custom:Tester: - > meera"},
		{issues.CmdSetAttribute, custom("Tester", "arjun"), "custom:Tester: meera > arjun"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			tc.payload["issueId"] = i.ID
			e.must(tc.command, tc.payload)
			if got := e.last(i.ID); got != tc.want {
				t.Fatalf("told %q", got)
			}
			// The same again changes nothing, and nothing is told.
			n := len(e.values(root, i.ID))
			e.must(tc.command, tc.payload)
			if got := e.values(root, i.ID); len(got) != n {
				t.Fatalf("a change to the same value told %q", got[n:])
			}
		})
	}
}

func (e *env) statusName(p issues.ProjectResult, statusID string) string {
	e.t.Helper()
	for _, s := range p.Statuses {
		if s.ID == statusID {
			return s.Name
		}
	}
	e.t.Fatalf("no status %s", statusID)
	return ""
}

func TestValuesOutliveTheStatus(t *testing.T) {
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	first, review := e.statusName(p, i.StatusID), id()
	e.must(issues.CmdCreateStatus, map[string]any{"projectId": p.ID, "statusId": review, "name": "Proofing", "category": "started"})
	e.must(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "statusId": review})
	e.must(issues.CmdRenameStatus, map[string]any{"projectId": p.ID, "statusId": review, "name": "Checking"})
	e.must(issues.CmdSetStatus, map[string]any{"issueId": i.ID, "statusId": i.StatusID})
	e.must(issues.CmdDeleteStatus, map[string]any{"projectId": p.ID, "statusId": review})
	got := strings.Join(e.values(root, i.ID)[1:], " | ")
	if want := "status: " + first + " > Proofing | status: Checking > " + first; got != want {
		t.Fatalf("told %q, want %q", got, want)
	}
}

func TestValuesOfClaims(t *testing.T) {
	c := newClaims(t)
	a, b := agentNamed(machineA), agentNamed(machineB)
	c.claim(a, "branch-a")
	c.claim(a, "branch-a") // Only renews it.
	c.clock = c.clock.Add(issues.QuietAfter)
	c.mustAs(b, issues.CmdClaimIssue, map[string]any{"takeOver": true})
	c.mustAs(b, issues.CmdReleaseIssue, map[string]any{})
	c.claim(a, "branch-a")
	c.mustAs(a, issues.CmdSetStatus, map[string]any{"statusId": c.status("Done")})
	got := strings.Join(c.values(root, c.issue.ID)[1:], " | ")
	want := "claim: - > " + machineA + ", branch-a | claim: " + machineA + ", branch-a > " + machineB + " | claim: " + machineB + " > - | " +
		"claim: - > " + machineA + ", branch-a | status: " + c.statusName(c.project, c.issue.StatusID) + " > Done; claim: " + machineA + ", branch-a > -"
	if got != want {
		t.Fatalf("told\n%s, want\n%s", got, want)
	}
}

// A restore is one entry that tells each field it put back.
func TestValuesOfARestore(t *testing.T) {
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	var saved history.Saved
	if err := json.Unmarshal(e.must(history.CmdSaveVersion, map[string]any{"itemKind": "issue", "itemId": i.ID}), &saved); err != nil {
		t.Fatal(err)
	}
	e.must(issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": "Sand"})
	e.must(issues.CmdSetPriority, map[string]any{"issueId": i.ID, "priority": "low"})
	e.must(history.CmdRestoreVersion, map[string]any{"itemKind": "issue", "itemId": i.ID, "versionId": saved.Version.ID,
		"baseRevision": e.byKey(i.Key).Issue.Revision})
	if got := e.last(i.ID); got != "title: Sand > Paint; priority: low > none" {
		t.Fatalf("told %q", got)
	}
}

// One command that changes several issues tells each one's own values.
func TestValuesOfABulkChange(t *testing.T) {
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	parent := e.issue(p.ID, "Parent")
	e.must(issues.CmdCreateIssues, map[string]any{"projectId": p.ID, "issues": []map[string]any{
		{"title": "One", "parent": parent.Key}, {"title": "Two", "parent": parent.Key}}})
	one, two := e.byKey("BLD-2").Issue, e.byKey("BLD-3").Issue
	if got := e.values(root, one.ID); len(got) != 1 || got[0] != "" {
		t.Fatalf("a new issue tells %q", got)
	}
	e.must(issues.CmdSetTitle, map[string]any{"issueId": parent.ID, "title": "Parent now"})
	if _, err := e.trash(parent.ID, "detach"); err != nil {
		t.Fatal(err)
	}
	for _, i := range []issues.IssueDetail{one, two} {
		if got := e.last(i.ID); got != "parent: ? > -" {
			t.Errorf("%s tells %q while its parent is in the trash", i.Key, got)
		}
	}
	e.orgExec(`UPDATE issue SET trash_unit_id = NULL WHERE issue_id = ?`, parent.ID)
	for _, i := range []issues.IssueDetail{one, two} {
		if got := e.last(i.ID); got != "parent: BLD-1 Parent now > -" {
			t.Errorf("%s tells %q", i.Key, got)
		}
	}
}

// A value that names an item is told only to who can open the item now.
func TestValuesTheReaderMayNotSee(t *testing.T) {
	e := withHistory(newEnv(t))
	p, secret := e.project("Build", "BLD"), e.project("Secret plans", "SEC")
	i, parent := e.issue(p.ID, "Paint"), e.issue(p.ID, "Parent")
	e.must(issues.CmdSetParent, map[string]any{"issueId": i.ID, "parentId": parent.ID})
	// No command moves an issue between projects yet: write what one would.
	changes, err := json.Marshal([]pipeline.FieldChange{{Field: "project",
		From: &pipeline.FieldValue{Text: secret.Name, ID: secret.ID, Kind: issues.KindProject},
		To:   &pipeline.FieldValue{Text: p.Name, ID: p.ID, Kind: issues.KindProject}}})
	if err != nil {
		t.Fatal(err)
	}
	e.must(issues.CmdSetTitle, map[string]any{"issueId": i.ID, "title": "Moved"})
	e.orgExec(`UPDATE activity SET changes = ? WHERE command = 'issues.SetTitle'`, string(changes))

	only := e.actorFor(e.user("kiran", "project", p.ID), access.KindUser, "")
	if got := e.last(i.ID); got != "project: Secret plans > Build" {
		t.Errorf("root is told %q", got)
	}
	if got := e.values(only, i.ID); got[1] != "parent: - > BLD-2 Parent" || got[2] != "project: ? > Build" {
		t.Errorf("a reader of one project is told %q", got)
	}
	e.must(history.CmdTrashItem, map[string]any{"itemKind": "project", "itemId": secret.ID})
	if got := e.last(i.ID); got != "project: ? > Build" {
		t.Errorf("root is told %q of a project in the trash", got)
	}
	gone, err := e.trash(parent.ID, "detach")
	if err != nil {
		t.Fatal(err)
	}
	e.must(history.CmdPurgeWorkspaceItem, map[string]any{"itemKind": "issue", "itemId": parent.ID, "workspaceId": e.ws, "trashUnitId": gone.TrashUnitID})
	if got := e.values(root, i.ID); got[1] != "parent: - > ?" || got[3] != "parent: ? > -" {
		t.Errorf("root is told %q of a parent deleted for good", got)
	}
}

func TestValuesOfOldRows(t *testing.T) {
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	e.must(issues.CmdSetDueDate, map[string]any{"issueId": i.ID, "dueDate": "2027-02-01"})
	e.orgExec(`UPDATE activity SET changes = NULL`)
	x := e.timeline(root, i.ID, "", 50).Entries[1]
	if x.Changes != nil || strings.Join(x.ChangedFields, ",") != "dueDate" {
		t.Fatalf("old row = %+v", x)
	}
	if raw, err := json.Marshal(x); err != nil || strings.Contains(string(raw), `"changes"`) {
		t.Fatalf("old row = %s, %v", raw, err)
	}
	if got := e.values(root, i.ID); len(got) != 2 {
		t.Fatalf("old rows = %q", got)
	}
}
