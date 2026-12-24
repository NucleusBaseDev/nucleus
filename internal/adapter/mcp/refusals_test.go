package mcp_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// What a tool checks itself, before or around the command it wraps.

// TestArgumentRefusals: a tool refuses arguments that name nothing to do or
// two things at once, before it looks at the item: the items here don't
// exist, except where issue_unlink reads the issue first.
func TestArgumentRefusals(t *testing.T) {
	s := newSpace(t)
	s.issue("I")
	missing := uuid.NewV7().String()
	for name, c := range map[string]struct {
		tool    string
		args    args
		message string
	}{
		"empty status":         {"issue_set_status", args{"key": "BLD-99", "status": ""}, "status must not be empty"},
		"empty type":           {"issue_set_type", args{"key": "BLD-99", "type": ""}, "type must not be empty"},
		"no labels":            {"issue_change_labels", args{"key": "BLD-99", "add": []string{}}, "give labels to add or remove"},
		"unlink nothing":       {"issue_unlink", args{"key": "BLD-99"}, "give linkId, or type and to"},
		"unlink by both":       {"issue_unlink", args{"key": "BLD-99", "linkId": "x", "type": "blocks", "to": "BLD-1"}, "give linkId, or type and to"},
		"unlink without to":    {"issue_unlink", args{"key": "BLD-1", "type": "blocks"}, "give both type and to"},
		"unlink without type":  {"issue_unlink", args{"key": "BLD-1", "to": "BLD-1"}, "give both type and to"},
		"direction":            {"issue_list_linked_pages", args{"key": "BLD-99", "direction": "both"}, "direction must be incoming or outgoing"},
		"tag nothing":          {"kb_set_ai_tag", args{}, "give pageId or folderId"},
		"tag two":              {"kb_set_ai_tag", args{"pageId": missing, "folderId": missing}, "give pageId or folderId"},
		"folder and workspace": {"kb_read_folder", args{"folderId": missing, "workspaceId": missing}, "give folderId, or workspaceId for its Home folder"},
	} {
		t.Run(name, func(t *testing.T) {
			e := s.refused(pipeline.CodeValidation, c.tool, c.args)
			if e.Message != c.message || e.Details["reason"] != "arguments" {
				t.Errorf("refusal = %q %v, want %q", e.Message, e.Details, c.message)
			}
		})
	}
}

// cursorOf encodes a cursor's fields as the tools do.
func cursorOf(t *testing.T, fields args) string {
	t.Helper()
	b, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// TestLinkedPagesCursorIsBoundToItsList: a cursor works only for the
// organization, issue and direction it was given for, and only whole. Each
// case changes one thing in a cursor that works.
func TestLinkedPagesCursorIsBoundToItsList(t *testing.T) {
	s := newSpace(t)
	id := s.issue("I").str("issueId")
	page := s.page(s.home, "P", "x")
	s.ok("issue_link_page", args{"key": "BLD-1", "pageId": page})
	store, start := sqlite.NewLinksStore(s.m), time.Time{}
	_, current, err := store.IndexedIssuePageGroups(t.Context(), s.org, id, false, start, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	_, old, err := store.IssuePageGroups(t.Context(), s.org, id, false, start, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	good := func(change args) args {
		fields := args{"v": 2, "o": s.org, "i": id, "d": "outgoing", "t": time.Now().UTC(), "p": page, "s": current}
		maps.Copy(fields, change)
		return fields
	}
	list := func(cursor string) args { return args{"key": "BLD-1", "direction": "outgoing", "cursor": cursor} }
	s.ok("issue_list_linked_pages", list(cursorOf(t, good(nil))))
	// A cursor from before links were indexed has no version.
	s.ok("issue_list_linked_pages", list(cursorOf(t, good(args{"v": 0, "s": old}))))

	whole, err := json.Marshal(good(nil))
	if err != nil {
		t.Fatal(err)
	}
	cursors := map[string]string{"too long": base64.RawURLEncoding.EncodeToString(append(whole, strings.Repeat(" ", 100)...))}
	for name, change := range map[string]args{
		"version":          {"v": 1, "s": current},
		"organization":     {"o": uuid.NewV7().String()},
		"issue":            {"i": uuid.NewV7().String()},
		"direction":        {"d": "incoming"},
		"no time":          {"t": start},
		"page":             {"p": "x"},
		"another snapshot": {"s": strings.Repeat("a", 22)},
		"unknown field":    {"x": 1},
	} {
		cursors[name] = cursorOf(t, good(change))
	}
	for name, cursor := range cursors {
		t.Run(name, func(t *testing.T) {
			e := s.refused(pipeline.CodeValidation, "issue_list_linked_pages", list(cursor))
			if e.Details["reason"] != "cursor" {
				t.Errorf("refusal = %+v", e)
			}
		})
	}
	// An issue that isn't there is that, whatever the cursor.
	s.refused(pipeline.CodeNotFound, "issue_list_linked_pages", args{"key": "BLD-9", "direction": "outgoing", "cursor": "bad"})
}

// TestIssueListCursorIsBoundToItsList: a cursor works only for the project
// and order it was given for; one from before sorting existed still does.
func TestIssueListCursorIsBoundToItsList(t *testing.T) {
	s := newSpace(t)
	s.ok("issue_create_many", args{"projectId": s.project, "issues": []args{{"title": "a"}, {"title": "b"}, {"title": "c"}}})
	legacy := s.ok("issue_list", args{"projectId": s.project, "group": "status", "cursor": cursorOf(t, args{"p": s.project, "b": 3})})
	var keys []string
	for _, i := range legacy.list("issues") {
		keys = append(keys, i.str("key"))
	}
	if !slices.Equal(keys, []string{"BLD-2", "BLD-1"}) || legacy["groups"] != nil {
		t.Errorf("after BLD-3 = %v, groups %v", keys, legacy["groups"])
	}
	for name, fields := range map[string]args{
		"project": {"p": uuid.NewV7().String(), "b": 3},
		"number":  {"p": s.project, "b": 0},
		"order":   {"p": s.project, "b": 3, "s": "title.asc"},
	} {
		t.Run(name, func(t *testing.T) {
			e := s.refused(pipeline.CodeValidation, "issue_list", args{"projectId": s.project, "cursor": cursorOf(t, fields)})
			if e.Details["reason"] != "cursor" {
				t.Errorf("refusal = %+v", e)
			}
		})
	}
}

// TestIssueTodayScopeAndPages: today's issues come in pages cut by size, and
// an organization or workspace the user can't see is not_found.
func TestIssueTodayScopeAndPages(t *testing.T) {
	s := newSpace(t)
	member := s.agent("arjun", "editor")
	const count = 90
	items := make([]args, count)
	for k := range items {
		items[k] = args{"title": fmt.Sprintf("%02d %s", k, strings.Repeat("t", 40))}
	}
	s.ok("issue_create_many", args{"projectId": s.project, "issues": items})
	for k := range items {
		key := fmt.Sprintf("BLD-%d", k+1)
		s.dispatch(issues.CmdSetAssignee, args{"orgId": s.org, "issueId": s.ok("issue_get", args{"key": key}).str("issueId"), "assigneeId": member.userID})
		s.ok("issue_set_due_date", args{"key": key, "dueDate": "2020-01-01"})
	}
	seen, pages, cursor := map[string]bool{}, 0, ""
	for {
		l := member.ok("issue_today", args{"cursor": cursor})
		for _, i := range l.list("items") {
			seen[i.obj("issue").str("key")] = true
		}
		pages++
		if cursor = l.str("nextCursor"); cursor == "" || pages > count {
			break
		}
	}
	if len(seen) != count || pages < 2 {
		t.Errorf("%d issues in %d pages, want %d in several", len(seen), pages, count)
	}
	unseen := s.refused(pipeline.CodeNotFound, "issue_today", args{"workspaceId": uuid.NewV7().String()})
	if unseen.Message != "scope not found" {
		t.Errorf("unknown workspace = %+v", unseen)
	}
	stranger := s.agent("kiran", "")
	hidden := stranger.refused(pipeline.CodeNotFound, "issue_today", args{})
	s.dispatch(org.CmdTrashOrg, args{"orgId": s.org})
	gone := stranger.refused(pipeline.CodeNotFound, "issue_today", args{})
	if hidden.Message != "organization not found" || gone.Message != hidden.Message {
		t.Errorf("hidden organization = %+v, trashed = %+v", hidden, gone)
	}
}

// TestOrgListShowsOnlyWhatIsGranted: a user with a role on one project sees
// that project, in its workspace and organization, and nothing beside it.
func TestOrgListShowsOnlyWhatIsGranted(t *testing.T) {
	s := newSpace(t)
	s.createProject(s.org, s.ws, "Hidden project", "HID")
	other, _ := s.createOrg("Hidden organization")
	list := func(who *space) string {
		t.Helper()
		b, err := json.Marshal(structured[any](t, call(t, who.cs, nil)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if all := list(s); !strings.Contains(all, "Hidden project") || !strings.Contains(all, other) {
		t.Fatalf("root = %s", all)
	}
	one := list(s.agentOn("arjun", "project", s.project, "read_only"))
	if !strings.Contains(one, s.project) || strings.Contains(one, "Hidden") || strings.Contains(one, other) {
		t.Errorf("a project's reader = %s", one)
	}
	if none := list(s.agent("kiran", "")); none != `{"orgs":[]}` {
		t.Errorf("no role = %s", none)
	}
}
