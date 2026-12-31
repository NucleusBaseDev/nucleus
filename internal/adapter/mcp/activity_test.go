package mcp_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// agent makes a user holding role on the organization (or no role for ""),
// and connects an agent with that user's token.
func (s *space) agent(name, role string) *space {
	s.t.Helper()
	return s.agentOn(name, "org", s.org, role)
}

// agentOn is agent with the role granted on one resource.
func (s *space) agentOn(name, kind, resourceID, role string) *space {
	s.t.Helper()
	id := uuid.NewV7().String()
	s.exec(`INSERT INTO users (user_id, username, username_fold, password_hash, created_at)
		VALUES (?, ?, ?, 'x', '2026-11-28T00:00:00.000000000Z')`, id, name, name)
	if role != "" {
		s.dispatch(org.CmdGrantRole, args{"orgId": s.org, "userId": id, "resourceKind": kind, "resourceId": resourceID, "role": role})
	}
	raw, hash, hint, err := org.NewTokenSecret()
	if err != nil {
		s.t.Fatal(err)
	}
	payload, _ := json.Marshal(args{"tokenId": uuid.NewV7().String(), "name": "theirs", "tokenHash": hash, "prefixHint": hint})
	if _, err := s.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: uuid.NewV7().String(),
		Name: org.CmdCreateAccessToken, Payload: payload, Actor: access.UserActor(id)}); err != nil {
		s.t.Fatal(err)
	}
	return &space{env: s.env, t: s.t, org: s.org, ws: s.ws, home: s.home, project: s.project, userID: id,
		cs: s.mustConnect(raw, v2026, "codex")}
}

func (s *space) activity(a args) []result {
	s.t.Helper()
	a["workspaceId"] = s.ws
	return s.ok("activity_list", a).list("entries")
}

// Matrix FR-70: one entry per command, agent label, version, filters.
func TestActivityList(t *testing.T) {
	s := newSpace(t)
	f := s.folder(s.home, "Specs")
	p := s.page(f, "Plan", "first")
	got := s.ok("kb_read_page", args{"pageId": p})
	s.ok("kb_update_page", args{"pageId": p, "markdown": "second", "baseContentRevision": got.num("contentRevision")})
	iss := s.issue("Fix it")
	s.ok("issue_set_status", args{"key": iss.str("key"), "status": "In progress"})

	all := s.activity(args{})
	// The space's project create is the oldest entry (about the project).
	if len(all) != 6 {
		t.Fatalf("entries = %d, want 6: %+v", len(all), all)
	}
	// Newest first.
	if all[0].str("command") != "issues.SetStatus" || all[4].str("command") != "kb.CreateFolder" ||
		all[5].str("command") != "issues.CreateProject" || all[5].str("itemKind") != "project" {
		t.Errorf("order: %s … %s, %s", all[0].str("command"), all[4].str("command"), all[5].str("command"))
	}
	checkUpdateEntry(t, all[2], f)
	if all[0].str("itemKey") != iss.str("key") || all[0].str("projectId") != s.project {
		t.Errorf("issue entry = %+v", all[0])
	}

	checkActivityFilters(t, s, f, all[2].str("id"))

	checkActivityOfProjectOnly(t, s)

	up := all[2]
	// Pruned version: the entry says it expired and offers no revert.
	s.orgExec(`DELETE FROM version WHERE version_id = ?`, up.str("versionId"))
	for _, e := range s.activity(args{}) {
		if e.str("id") == up.str("id") && (e["versionExpired"] != true || e["canRevert"] != false) {
			t.Errorf("expired entry = %+v", e)
		}
	}

	// No access: a user without a role sees no workspace; a read-only one
	// sees the entries but cannot revert.
	s.agent("arjun", "").refused(pipeline.CodeNotFound, "activity_list", args{"workspaceId": s.ws})
	ro := s.agent("meera", "read_only")
	for _, e := range ro.activity(args{}) {
		if e["canRevert"] == true {
			t.Errorf("read-only entry offers revert: %+v", e)
		}
	}
}

// checkUpdateEntry checks the entry of the page's update.
func checkUpdateEntry(t *testing.T, up result, folder string) {
	t.Helper()
	if up.str("actorLabel") != "Vipin (claude-code)" {
		t.Errorf("actor label = %q", up.str("actorLabel"))
	}
	if up.str("action") != "update" || up.str("itemKind") != "page" || up.str("itemName") != "Plan" ||
		up.str("folderId") != folder || up.str("versionId") == "" || up["versionExpired"] != nil || up["canRevert"] != true ||
		up.str("revertVersionId") == "" || up.str("revertVersionId") == up.str("versionId") {
		t.Errorf("update entry = %+v", up)
	}
	if fields := up["changedFields"].([]any); len(fields) != 1 || fields[0] != "content" {
		t.Errorf("changedFields = %v", fields)
	}
}

// checkActivityFilters filters the entries and reads them by pages; third is the
// id of the third newest.
func checkActivityFilters(t *testing.T, s *space, folder, third string) {
	t.Helper()
	for _, tc := range []struct {
		filter args
		want   int
	}{
		{args{"action": "create"}, 4},
		{args{"itemKind": "page"}, 2},
		{args{"projectId": s.project}, 3},
		{args{"folderId": folder}, 3},
		{args{"client": "nobody"}, 0},
		{args{"since": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}, 0},
		{args{"until": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}, 6},
	} {
		if n := len(s.activity(tc.filter)); n != tc.want {
			t.Errorf("filter %v = %d entries, want %d", tc.filter, n, tc.want)
		}
	}

	// Pagination by nextCursor.
	page1 := s.ok("activity_list", args{"workspaceId": s.ws, "limit": 2})
	page2 := s.ok("activity_list", args{"workspaceId": s.ws, "limit": 2, "cursor": page1.str("nextCursor")})
	if len(page1.list("entries")) != 2 || len(page2.list("entries")) != 2 ||
		page2.list("entries")[0].str("id") != third {
		t.Errorf("pages = %+v / %+v", page1, page2)
	}
	s.refused(pipeline.CodeValidation, "activity_list", args{"workspaceId": s.ws, "cursor": "nonsense"})
	s.refused(pipeline.CodeValidation, "activity_list", args{"workspaceId": s.ws, "since": "yesterday"})
}

// checkActivityOfProjectOnly: access is by entry. A user granted only the
// project sees its issue and project entries and none of the pages or folders.
func checkActivityOfProjectOnly(t *testing.T, s *space) {
	t.Helper()
	only := s.agentOn("kiran", "project", s.project, "read_only")
	seen := only.activity(args{})
	if len(seen) != 3 {
		t.Errorf("project-only viewer sees %d entries, want 3: %+v", len(seen), seen)
	}
	for _, e := range seen {
		if k := e.str("itemKind"); k != "issue" && k != "project" {
			t.Errorf("project-only viewer sees %+v", e)
		}
	}
	// The page stays full by fetching past the hidden entries.
	if pg := only.ok("activity_list", args{"workspaceId": s.ws, "limit": 1}); len(pg.list("entries")) != 1 {
		t.Errorf("limit 1 page = %+v", pg)
	}
}

// Matrix FR-70: autosaves from one tab within 10 minutes share one row.
func TestActivityCoalescesAutosaves(t *testing.T) {
	s := newSpace(t)
	p := s.page(s.home, "Notes", "")
	tab := uuid.NewV7().String()
	block := uuid.NewV7().String()
	write := func(base int64) {
		b, _ := json.Marshal(args{"orgId": s.org, "pageId": p, "baseContentRevision": base,
			"content": args{"schemaVersion": 1, "content": []any{args{"type": "paragraph", "attrs": args{"id": block},
				"content": []any{args{"type": "text", "text": "x" + uuid.NewV7().String()}}}}}})
		a := rootActor()
		if _, err := s.d.Dispatch(context.Background(), pipeline.Envelope{CommandID: uuid.NewV7().String(),
			Name: kb.CmdUpdatePageContent, TabID: tab, Payload: b, Actor: a}); err != nil {
			t.Fatal(err)
		}
	}
	for base := int64(1); base <= 5; base++ {
		write(base)
	}
	var n int
	s.sql(`SELECT count(*) FROM activity WHERE command = 'kb.UpdatePageContent'`, func(sc interface{ Scan(...any) error }) {
		if err := sc.Scan(&n); err != nil {
			t.Fatal(err)
		}
	})
	if n != 1 {
		t.Fatalf("autosave rows = %d, want 1", n)
	}
	// After the window, a new row.
	s.orgExec(`UPDATE activity SET updated_at = '2020-01-01T00:00:00.000000000Z' WHERE command = 'kb.UpdatePageContent'`)
	write(6)
	s.sql(`SELECT count(*) FROM activity WHERE command = 'kb.UpdatePageContent'`, func(sc interface{ Scan(...any) error }) {
		if err := sc.Scan(&n); err != nil {
			t.Fatal(err)
		}
	})
	if n != 2 {
		t.Fatalf("rows after the window = %d, want 2", n)
	}
}

// Matrix FR-64: trash a folder as one unit; reads say trashed.
func TestTrash(t *testing.T) {
	s := newSpace(t)
	f := s.folder(s.home, "Old")
	sub := s.folder(f, "Older")
	p1 := s.page(f, "A", "a")
	p2 := s.page(sub, "B", "b")
	keep := s.page(s.home, "Keep", "k")

	res := s.ok("kb_trash_folder", args{"folderId": f})
	if len(res.list("items")) != 4 || res.str("trashUnitId") == "" {
		t.Fatalf("trash = %+v", res)
	}
	var units, stamped int
	s.sql(`SELECT count(*) FROM trash_unit`, func(sc interface{ Scan(...any) error }) { _ = sc.Scan(&units) })
	s.sql(`SELECT (SELECT count(*) FROM folder WHERE trash_unit_id = ?) + (SELECT count(*) FROM page WHERE trash_unit_id = ?)`,
		func(sc interface{ Scan(...any) error }) { _ = sc.Scan(&stamped) }, res.str("trashUnitId"), res.str("trashUnitId"))
	if units != 1 || stamped != 4 {
		t.Errorf("units = %d, stamped = %d", units, stamped)
	}
	for _, id := range []string{p1, p2} {
		s.refused(pipeline.CodeTrashed, "kb_read_page", args{"pageId": id})
	}
	s.refused(pipeline.CodeTrashed, "kb_list_folder", args{"folderId": sub})
	listed := s.ok("kb_list_folder", args{"folderId": s.home})
	if len(listed.list("folders")) != 0 || len(listed.list("pages")) != 1 || listed.list("pages")[0].str("pageId") != keep {
		t.Errorf("home after trash = %+v", listed)
	}
	// Trashing again: already gone.
	s.refused(pipeline.CodeNotFound, "kb_trash_page", args{"pageId": p1})

	// The entry names the actor, and the version labelled with the trasher.
	e := s.activity(args{"action": "trash"})
	if len(e) != 1 || e[0].str("itemId") != f || e[0]["itemLive"] != false {
		t.Errorf("trash entries = %+v", e)
	}

	pg := s.page(s.home, "Gone", "g")
	s.ok("kb_trash_page", args{"pageId": pg})
	if v := s.versions(pg); len(v) < 2 {
		t.Errorf("versions of a trashed page = %v", v)
	}
	pe := s.activity(args{"action": "trash", "itemKind": "page"})
	if len(pe) != 1 || pe[0].str("versionId") == "" {
		t.Errorf("page trash entry = %+v", pe)
	}

	iss := s.issue("Drop")
	s.refused(pipeline.CodeValidation, "issue_trash", args{"key": iss.str("key"), "subIssues": "maybe"})
	s.ok("issue_trash", args{"key": iss.str("key")})
	s.refused(pipeline.CodeTrashed, "issue_get", args{"key": iss.str("key")})
	if l := s.ok("issue_list", args{"projectId": s.project}).list("issues"); len(l) != 0 {
		t.Errorf("issues after trash = %+v", l)
	}

	// Home is never trashed.
	s.refused(pipeline.CodeValidation, "kb_trash_folder", args{"folderId": s.home})
}

// Matrix FR-64: never under Non-AI; an Admin trashes what others created.
func TestTrashRefusals(t *testing.T) {
	s := newSpace(t)
	f := s.folder(s.home, "Mixed")
	secret := s.page(f, "Secret", "s")
	s.tagByUser(kb.CmdSetNonAITag, kb.KindPage, secret)
	s.refused(pipeline.CodeNonAI, "kb_trash_folder", args{"folderId": f})
	s.refused(pipeline.CodeNonAI, "kb_trash_page", args{"pageId": secret})

	open := s.page(s.home, "Open", "o")
	admin := s.agent("boss", "admin")
	admin.ok("kb_trash_page", args{"pageId": open})
}

// Matrix FR-65: skills under the Skills folder at any depth.
func TestSkills(t *testing.T) {
	s := newSpace(t)
	if l := s.ok("skill_list", args{"workspaceId": s.ws}).list("skills"); len(l) != 0 {
		t.Fatalf("skills without a folder = %+v", l)
	}
	sk := s.folder(s.home, "skills")
	sub := s.folder(sk, "Review")
	s.page(sk, "Fix", "# Fix\n\nDo it.\n")
	deep := s.page(sub, "Checklist", "- one\n")
	hidden := s.page(sk, "Private", "p")
	s.tagByUser(kb.CmdSetNonAITag, kb.KindPage, hidden)
	trashed := s.page(sk, "Old", "o")
	s.ok("kb_trash_page", args{"pageId": trashed})
	// A page tagged AI inside a Non-AI folder is still under Non-AI.
	locked := s.folder(sk, "Locked")
	inner := s.page(locked, "Inner", "i")
	s.tagByUser(kb.CmdSetUserAITag, kb.KindPage, inner)
	s.tagByUser(kb.CmdSetNonAITag, kb.KindFolder, locked)
	other := s.folder(s.home, "Notes")
	s.page(other, "Fix", "not a skill")

	l := s.ok("skill_list", args{"workspaceId": s.ws}).list("skills")
	if len(l) != 2 || l[0].str("name") != "Fix" || l[1].str("name") != "Checklist" || l[1].str("path") != "Review" ||
		l[1].str("pageId") != deep || l[1].num("revision") < 1 {
		t.Fatalf("skills = %+v", l)
	}
	got := s.ok("skill_get", args{"workspaceId": s.ws, "name": "fix"})
	if got.str("markdown") != "# Fix\n\nDo it.\n" {
		t.Errorf("skill_get = %+v", got)
	}
	if s.ok("skill_get", args{"workspaceId": s.ws, "name": "review/checklist"}).str("pageId") != deep {
		t.Error("skill by path")
	}
	if s.ok("skill_get", args{"workspaceId": s.ws, "pageId": deep}).str("name") != "Checklist" {
		t.Error("skill by page id")
	}
	s.refused(pipeline.CodeNotFound, "skill_get", args{"workspaceId": s.ws, "name": "Private"})
	s.refused(pipeline.CodeNotFound, "skill_get", args{"workspaceId": s.ws, "pageId": trashed})
	s.agent("arjun", "").refused(pipeline.CodeNotFound, "skill_list", args{"workspaceId": s.ws})
}

// kb_read_folder returns every page of a folder in one call.
func TestReadFolderCriteria(t *testing.T) {
	s := newSpace(t)
	f := s.folder(s.home, "Docs")
	s.ok("kb_set_folder_purpose", args{"folderId": f, "purpose": "Product docs"})
	s.ok("kb_set_ai_tag", args{"folderId": f})
	a := s.page(f, "A", "alpha")
	s.page(f, "B", "beta")
	gone := s.page(f, "C", "gamma")
	s.ok("kb_trash_page", args{"pageId": gone})
	s.folder(f, "Sub")

	r := s.ok("kb_read_folder", args{"folderId": f})
	if r.obj("folder").str("purpose") != "Product docs" || r.obj("folder").str("tag") != "ai" {
		t.Errorf("folder = %+v", r.obj("folder"))
	}
	pages := r.list("pages")
	if len(pages) != 2 || pages[0].str("pageId") != a || pages[0].str("name") != "A" ||
		pages[0].str("markdown") != "alpha\n" || pages[0].num("revision") < 1 || pages[0].num("contentRevision") != 1 {
		t.Fatalf("pages = %+v", pages)
	}
	s.agent("arjun", "").refused(pipeline.CodeNotFound, "kb_read_folder", args{"folderId": f})
}

// Both tools tell an agent what a change was from and to.
func TestActivityTellsValues(t *testing.T) {
	s := newSpace(t)
	parent, iss := s.issue("Parent"), s.issue("Fix it")
	key := iss.str("key")
	s.ok("issue_set_parent", args{"key": key, "parent": parent.str("key")})
	s.ok("issue_set_due_date", args{"key": key, "dueDate": "2027-02-01"})
	want := `[{"field":"parent","from":null,"to":{"id":"` + parent.str("issueId") + `","key":"` + parent.str("key") + `","kind":"issue","text":"Parent"}}]`
	wantDue := `[{"field":"dueDate","from":null,"to":{"text":"2027-02-01"}}]`

	feed := s.activity(args{})
	timeline := s.ok("issue_timeline", args{"key": key}).list("entries")
	for tool, got := range map[string][]result{
		"activity_list":  {feed[1], feed[0], feed[2]},
		"issue_timeline": {timeline[1], timeline[2], timeline[0]},
	} {
		for k, want := range []string{want, wantDue, "null"} {
			if raw, _ := json.Marshal(got[k]["changes"]); string(raw) != want {
				t.Errorf("%s: changes = %s, want %s", tool, raw, want)
			}
		}
	}
}
