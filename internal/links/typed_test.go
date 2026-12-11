package links_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// Typed issue links (FR-43, BEN-44): the plan's I/O matrix rows.

func (e *env) link(from, linkType, to string) (links.Link, error) {
	raw, err := e.dispatch(root, links.CmdLinkIssues, map[string]any{"linkId": id(), "fromIssueId": from, "type": linkType, "toIssueId": to})
	var l links.Link
	if err == nil {
		err = jsonInto(raw, &l)
	}
	return l, err
}

func typedSeen(l links.IssueLinks) map[string]string {
	out := map[string]string{}
	for _, t := range l.Typed {
		out[t.Issue.Key] += t.Type + ";"
	}
	return out
}

func reasonOf(t *testing.T, err error, c pipeline.Code, want string) {
	t.Helper()
	if pe := code(t, err, c); pe.Details["reason"] != want {
		t.Fatalf("reason = %v (%s), want %s", pe.Details["reason"], pe.Message, want)
	}
}

func TestTypedLinks(t *testing.T) {
	e := newEnv(t)
	p := e.project("BLD")
	a := e.issue(p.ID, "A", nil)
	b := e.issue(p.ID, "B", nil)
	c := e.issue(p.ID, "C", nil)

	l, err := e.link(a.ID, "blocks", b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if l.SourceID != a.ID || l.TargetID != b.ID || l.LinkType != "blocks" || l.Origin != links.OriginExplicit {
		t.Fatalf("link = %+v", l)
	}
	if got := typedSeen(e.issueLinks(a.ID)); got[b.Key] != "blocks;" {
		t.Fatalf("A sees %v", got)
	}
	if got := typedSeen(e.issueLinks(b.ID)); got[a.Key] != "is blocked by;" {
		t.Fatalf("B sees %v", got)
	}
	// The other direction is another link; a second A blocks B is not.
	if _, err := e.link(b.ID, "blocks", a.ID); err != nil {
		t.Fatal(err)
	}
	_, err = e.link(a.ID, "blocks", b.ID)
	reasonOf(t, err, pipeline.CodeConflict, "link_taken")

	// relates is stored once, from the lower id: either direction is taken.
	if _, err := e.link(c.ID, "relates", a.ID); err != nil {
		t.Fatal(err)
	}
	_, err = e.link(a.ID, "relates", c.ID)
	reasonOf(t, err, pipeline.CodeConflict, "link_taken")
	if got := typedSeen(e.issueLinks(a.ID)); got[c.Key] != "relates to;" {
		t.Fatalf("A sees %v", got)
	}
	if got := typedSeen(e.issueLinks(c.ID)); got[a.Key] != "relates to;" {
		t.Fatalf("C sees %v", got)
	}
	if _, err := e.link(a.ID, "duplicates", c.ID); err != nil {
		t.Fatal(err)
	}
	if got := typedSeen(e.issueLinks(c.ID)); got[a.Key] != "relates to;is duplicated by;" {
		t.Fatalf("C sees %v", got)
	}

	_, err = e.link(a.ID, "blocks", a.ID)
	reasonOf(t, err, pipeline.CodeValidation, "self")
	_, err = e.link(a.ID, "follows", b.ID)
	reasonOf(t, err, pipeline.CodeValidation, "type")

	// Typed links stay out of the linked pages.
	if il := e.issueLinks(a.ID); len(il.Outgoing) != 0 || len(il.Incoming) != 0 {
		t.Fatalf("pages = %+v", il)
	}

	// Unlink by id from either end, and by the triple.
	if _, err := e.dispatch(root, links.CmdUnlinkIssues, map[string]any{"issueId": b.ID, "linkId": l.ID}); err != nil {
		t.Fatal(err)
	}
	if got := typedSeen(e.issueLinks(b.ID)); got[a.Key] != "blocks;" {
		t.Fatalf("after unlink B sees %v", got)
	}
	raw := e.must(links.CmdUnlinkIssues, map[string]any{"issueId": a.ID, "otherIssueId": c.ID, "type": "relates"})
	var res links.UnlinkResult
	if err := jsonInto(raw, &res); err != nil || !res.Removed {
		t.Fatalf("unlink triple = %s", raw)
	}
	raw = e.must(links.CmdUnlinkIssues, map[string]any{"issueId": a.ID, "otherIssueId": c.ID, "type": "relates"})
	if err := jsonInto(raw, &res); err != nil || res.Removed {
		t.Fatalf("repeat = %s", raw)
	}
	// A link id of another issue's link.
	other, _ := e.link(b.ID, "relates", c.ID)
	_, err = e.dispatch(root, links.CmdUnlinkIssues, map[string]any{"issueId": a.ID, "linkId": other.ID})
	code(t, err, pipeline.CodeNotFound)
}

func TestTypedLinksHideTrashedEnds(t *testing.T) {
	e := newEnv(t)
	p := e.project("BLD")
	q := e.project("OPS")
	a := e.issue(p.ID, "A", nil)
	b := e.issue(q.ID, "B", nil)
	if _, err := e.link(a.ID, "blocks", b.ID); err != nil {
		t.Fatal(err)
	}
	e.must(history.CmdTrashItem, map[string]any{"itemKind": "project", "itemId": q.ID})
	if il := e.issueLinks(a.ID); len(il.Typed) != 0 {
		t.Fatalf("trashed end shown: %+v", il.Typed)
	}
	e.must(history.CmdRestoreItem, map[string]any{"itemKind": "project", "itemId": q.ID})
	if got := typedSeen(e.issueLinks(a.ID)); got[b.Key] != "blocks;" {
		t.Fatalf("after restore A sees %v", got)
	}
	e.must(history.CmdTrashItem, map[string]any{"itemKind": "issue", "itemId": b.ID})
	if il := e.issueLinks(a.ID); len(il.Typed) != 0 {
		t.Fatalf("trashed issue shown: %+v", il.Typed)
	}
}

func TestTypedLinksNeedEditorOnBoth(t *testing.T) {
	e := newEnv(t)
	p := e.project("BLD")
	q := e.project("OPS")
	a := e.issue(p.ID, "A", nil)
	b := e.issue(q.ID, "B", nil)
	l, err := e.link(a.ID, "blocks", b.ID)
	if err != nil {
		t.Fatal(err)
	}
	uid := id()
	body, _ := json.Marshal(map[string]any{"userId": uid, "username": "ed"})
	ctx, err := org.PrepareNewPassword(context.Background(), "a long enough password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.Dispatch(ctx, pipeline.Envelope{CommandID: id(), Name: org.CmdCreateUser, Payload: body, Actor: root}); err != nil {
		t.Fatal(err)
	}
	e.must(org.CmdGrantRole, map[string]any{"userId": uid, "resourceKind": "project", "resourceId": p.ID, "role": "editor"})
	e.must(org.CmdGrantRole, map[string]any{"userId": uid, "resourceKind": "project", "resourceId": q.ID, "role": "read_only"})
	ed := e.actor(uid)
	_, err = e.dispatch(ed, links.CmdLinkIssues, map[string]any{"linkId": id(), "fromIssueId": a.ID, "type": "relates", "toIssueId": b.ID})
	code(t, err, pipeline.CodeForbidden)
	_, err = e.dispatch(ed, links.CmdUnlinkIssues, map[string]any{"issueId": a.ID, "linkId": l.ID})
	code(t, err, pipeline.CodeForbidden)
	if il := e.issueLinks(a.ID); len(il.Typed) != 1 {
		t.Fatalf("typed = %+v", il.Typed)
	}
}

// actor is a signed-in user with their grants, as a request builds it.
func (e *env) actor(userID string) access.Actor {
	e.t.Helper()
	st := sqlite.NewOrgStore(e.m)
	a, err := org.NewReader(st).ActorFor(context.Background(), userID, access.KindUser, "")
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

func TestTypedLinkActivityOnBothIssues(t *testing.T) {
	e := newEnv(t)
	e.d = pipeline.New(e.m, pipeline.Hooks{Auditor: sqlite.AuditHook{}, Activity: history.Activity{}}, nil)
	p := e.project("BLD")
	q := e.project("OPS")
	a := e.issue(p.ID, "A", nil)
	b := e.issue(q.ID, "B", nil)
	l, err := e.link(a.ID, "duplicates", b.ID)
	if err != nil {
		t.Fatal(err)
	}
	e.must(links.CmdUnlinkIssues, map[string]any{"issueId": b.ID, "linkId": l.ID})
	hr := history.NewReader(sqlite.NewHistoryStore(e.m))
	for _, pr := range []string{p.ID, q.ID} {
		list, ok, err := hr.Activity(context.Background(), root, e.org, e.ws, history.ActivityFilter{ProjectID: pr}, "", 50)
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		var n int
		for _, en := range list.Entries {
			if en.Command == links.CmdLinkIssues || en.Command == links.CmdUnlinkIssues {
				n++
				if len(en.ChangedFields) != 1 || en.ChangedFields[0] != "links" {
					t.Fatalf("entry = %+v", en)
				}
			}
		}
		if n != 2 {
			t.Fatalf("project %s: %d link entries in %+v", pr, n, list.Entries)
		}
	}
}

func jsonInto(raw json.RawMessage, v any) error { return json.Unmarshal(raw, v) }
