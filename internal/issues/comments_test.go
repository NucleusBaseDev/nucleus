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

// withHistory gives the env the versions and activity hooks.
func withHistory(e *env) *env {
	e.d = pipeline.New(e.m, pipeline.Hooks{Auditor: sqlite.AuditHook{}, Versions: history.Versions{}, Activity: history.Activity{}}, nil)
	return e
}

// events is the issue's activity as the adapters give it: history's item
// activity reader for the viewer.
func (e *env) events(a access.Actor, issueID string) issues.EventSource {
	page := history.NewReader(sqlite.NewHistoryStore(e.m)).ItemEvents(a, e.org, history.ItemIssue, issueID, issues.TimelineHiddenCommands)
	return func(ctx context.Context, after *issues.TimelineCursor, newest bool, limit int) ([]issues.TimelineEvent, bool, error) {
		var pos *history.ItemPosition
		if after != nil {
			pos = &history.ItemPosition{At: after.At, ID: after.ID}
		}
		evs, ok, err := page(ctx, pos, newest, limit)
		out := make([]issues.TimelineEvent, len(evs))
		for k, x := range evs {
			out[k] = issues.TimelineEvent(x)
		}
		return out, ok, err
	}
}

func (e *env) timeline(a access.Actor, issueID, cursor string, limit int) issues.Timeline {
	e.t.Helper()
	tl, ok, err := e.r.Timeline(context.Background(), a, e.org, issueID, cursor, limit, false, e.events(a, issueID))
	if err != nil || !ok {
		e.t.Fatalf("timeline: ok=%v err=%v", ok, err)
	}
	return tl
}

func (e *env) comment(a access.Actor, issueID, markdown string) (issues.TimelineEntry, error) {
	raw, err := e.dispatchAs(id(), issues.CmdAddComment, map[string]any{"issueId": issueID, "commentId": id(), "markdown": markdown}, a)
	var c issues.CommentAdded
	if err == nil {
		err = json.Unmarshal(raw, &c)
	}
	return c.TimelineEntry, err
}

func editorOn(orgID, userID string, role access.Role) access.Actor {
	return access.UserActor(userID).WithGrants([]access.Grant{{OrgID: orgID, Kind: "org", ID: orgID, Role: role}}, nil)
}

// TestAgentCommentIsAttributedAndNotVersioned: an agent's comment shows as
// "User (Client)", bumps the issue's revision once and keeps no version.
func TestAgentCommentIsAttributedAndNotVersioned(t *testing.T) {
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	uid := e.user("vipin", "org", e.org)
	agent := access.AgentActor(uid, "vipin", "Claude Code").WithGrants([]access.Grant{{OrgID: e.org, Kind: "org", ID: e.org, Role: access.RoleEditor}}, nil)
	hr := history.NewReader(sqlite.NewHistoryStore(e.m))
	before, _, _ := hr.Versions(context.Background(), root, e.org, issues.KindIssue, i.ID, "", 50)

	c, err := e.comment(agent, i.ID, "Looks **done** to me")
	if err != nil {
		t.Fatal(err)
	}
	if c.Kind != issues.EntryComment || c.ActorLabel != "vipin (Claude Code)" || c.ActorKind != "agent" || c.Client != "Claude Code" {
		t.Fatalf("comment = %+v", c)
	}
	if got := e.byKey(i.Key).Issue; got.Revision != i.Revision+1 || got.ContentRevision != i.ContentRevision {
		t.Fatalf("issue after comment = rev %d content %d, was %d %d", got.Revision, got.ContentRevision, i.Revision, i.ContentRevision)
	}
	after, _, _ := hr.Versions(context.Background(), root, e.org, issues.KindIssue, i.ID, "", 50)
	if len(after.Versions) != len(before.Versions) {
		t.Fatalf("versions %d -> %d", len(before.Versions), len(after.Versions))
	}
	// The activity feed names the comments; the timeline shows the comment
	// itself, after the create, and no event for it.
	feed, _, err := hr.Activity(context.Background(), root, e.org, e.ws, history.ActivityFilter{}, "", 10)
	if err != nil || len(feed.Entries) == 0 || fmt.Sprint(feed.Entries[0].ChangedFields) != "[comments]" {
		t.Fatalf("feed = %+v, %v", feed.Entries, err)
	}
	tl := e.timeline(root, i.ID, "", 0)
	if len(tl.Entries) != 2 || tl.Entries[0].Kind != issues.EntryEvent || tl.Entries[0].Action != "create" ||
		tl.Entries[1].ID != c.ID || !strings.Contains(string(tl.Entries[1].Body), "done") {
		t.Fatalf("timeline = %+v", tl.Entries)
	}
	// A replay of the same comment id changes nothing.
	raw, err := e.dispatchAs(id(), issues.CmdAddComment, map[string]any{"issueId": i.ID, "commentId": c.ID, "markdown": "other"}, agent)
	if err != nil || !strings.Contains(string(raw), c.ID) {
		t.Fatalf("replay = %s, %v", raw, err)
	}
	if got := e.byKey(i.Key).Issue.Revision; got != i.Revision+1 {
		t.Fatalf("replay bumped the issue to %d", got)
	}
}

func TestCommentRules(t *testing.T) {
	e := newEnv(t)
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	for _, payload := range []map[string]any{
		{"issueId": i.ID, "commentId": id()},
		{"issueId": i.ID, "commentId": id(), "markdown": "a", "content": docOf("b")},
		{"issueId": i.ID, "commentId": id(), "markdown": "   "},
	} {
		_, err := e.dispatch(issues.CmdAddComment, payload)
		_ = reason(t, err, pipeline.CodeValidation, "comment")
	}
	_, err := e.dispatch(issues.CmdAddComment, map[string]any{"issueId": i.ID, "commentId": id(), "markdown": strings.Repeat("word ", 60000)})
	_ = code(t, err, pipeline.CodeTooLarge)
	_, err = e.dispatch(issues.CmdAddComment, map[string]any{"issueId": i.ID, "commentId": id(), "content": docOf("As a tree")})
	if err != nil {
		t.Fatal(err)
	}
	reader := editorOn(e.org, e.user("rita", "", ""), access.RoleReadOnly)
	_, err = e.comment(reader, i.ID, "hi")
	_ = code(t, err, pipeline.CodeForbidden)
	if r, _ := pipeline.Lookup(issues.CmdAddComment); r.MinRole != access.RoleEditor {
		t.Fatalf("AddComment role = %v", r.MinRole)
	}
}

// TestTrashComment: the author or an Admin may trash a comment; another
// Editor may not. A trashed comment leaves the timeline.
func TestTrashComment(t *testing.T) {
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint")
	ana := editorOn(e.org, e.user("ana", "org", e.org), access.RoleEditor)
	bo := editorOn(e.org, e.user("bo", "org", e.org), access.RoleEditor)
	c, err := e.comment(ana, i.ID, "mine")
	if err != nil {
		t.Fatal(err)
	}
	if tl := e.timeline(ana, i.ID, "", 0); !tl.Entries[len(tl.Entries)-1].CanTrash {
		t.Fatal("the author cannot trash")
	}
	if tl := e.timeline(bo, i.ID, "", 0); tl.Entries[len(tl.Entries)-1].CanTrash {
		t.Fatal("another editor can trash")
	}
	trash := func(a access.Actor, commentID string) error {
		_, err := e.dispatchAs(id(), issues.CmdTrashComment, map[string]any{"issueId": i.ID, "commentId": commentID}, a)
		return err
	}
	_ = reason(t, trash(bo, c.ID), pipeline.CodeForbidden, "comment_author")
	rev := e.byKey(i.Key).Issue.Revision
	if err := trash(ana, c.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.byKey(i.Key).Issue.Revision; got != rev+1 {
		t.Fatalf("revision %d, want %d", got, rev+1)
	}
	for _, x := range e.timeline(root, i.ID, "", 0).Entries {
		if x.Kind == issues.EntryComment {
			t.Fatalf("trashed comment still shows: %+v", x)
		}
	}
	_ = code(t, trash(ana, c.ID), pipeline.CodeNotFound)
	// A retry of the add (same id, issue and author) returns the earlier
	// result even though the comment is in the trash.
	raw, err := e.dispatchAs(id(), issues.CmdAddComment, map[string]any{"issueId": i.ID, "commentId": c.ID, "markdown": "mine"}, ana)
	var again issues.CommentAdded
	if err != nil || json.Unmarshal(raw, &again) != nil || again.ID != c.ID {
		t.Fatalf("retry = %s, %v", raw, err)
	}
	// Restore follows the trash rule and brings it back to its place.
	restore := func(a access.Actor, commentID string) error {
		_, err := e.dispatchAs(id(), issues.CmdRestoreComment, map[string]any{"issueId": i.ID, "commentId": commentID}, a)
		return err
	}
	_ = reason(t, restore(bo, c.ID), pipeline.CodeForbidden, "comment_author")
	if err := restore(ana, c.ID); err != nil {
		t.Fatal(err)
	}
	if tl := e.timeline(root, i.ID, "", 0); tl.Entries[len(tl.Entries)-1].ID != c.ID {
		t.Fatalf("restored comment missing: %+v", tl.Entries)
	}
	_ = reason(t, restore(ana, c.ID), pipeline.CodeConflict, "not_trashed")
	// An Admin trashes anyone's comment, and may delete it for good.
	other, _ := e.comment(bo, i.ID, "bo's")
	if err := trash(root, other.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.dispatchAs(id(), issues.CmdPurgeComment, map[string]any{"issueId": i.ID, "commentId": other.ID}, root); err != nil {
		t.Fatal(err)
	}
	_ = code(t, restore(root, other.ID), pipeline.CodeNotFound)
}

// TestTimelinePages: 120 entries come back in three pages oldest first; a
// bad cursor is refused.
func TestTimelinePages(t *testing.T) {
	e := withHistory(newEnv(t))
	p := e.project("Build", "BLD")
	i := e.issue(p.ID, "Paint") // the create is the first entry
	for n := 1; n < 120; n++ {
		if _, err := e.comment(root, i.ID, fmt.Sprintf("comment %03d", n)); err != nil {
			t.Fatal(err)
		}
	}
	var all []issues.TimelineEntry
	cursor, pages := "", 0
	for {
		tl := e.timeline(root, i.ID, cursor, 0)
		pages++
		all = append(all, tl.Entries...)
		if tl.NextCursor == "" {
			break
		}
		cursor = tl.NextCursor
	}
	if pages != 3 || len(all) != 120 || all[0].Kind != issues.EntryEvent {
		t.Fatalf("pages = %d, entries = %d", pages, len(all))
	}
	for k := 2; k < len(all); k++ {
		if !strings.Contains(string(all[k].Body), fmt.Sprintf("comment %03d", k)) {
			t.Fatalf("entry %d = %s", k, all[k].Body)
		}
	}
	if tl := e.timeline(root, i.ID, "", 500); len(tl.Entries) != 120 || tl.NextCursor != "" {
		t.Fatalf("max page = %d", len(tl.Entries))
	}
	_, _, err := e.r.Timeline(context.Background(), root, e.org, i.ID, "nope", 0, false, e.events(root, i.ID))
	_ = reason(t, err, pipeline.CodeValidation, "cursor")
	// Newest first opens at the end; its cursor does not continue the other order.
	last, _, err := e.r.Timeline(context.Background(), root, e.org, i.ID, "", 50, true, e.events(root, i.ID))
	if err != nil || len(last.Entries) != 50 || !strings.Contains(string(last.Entries[0].Body), "comment 119") {
		t.Fatalf("newest = %v %v", len(last.Entries), err)
	}
	older, _, _ := e.r.Timeline(context.Background(), root, e.org, i.ID, last.NextCursor, 50, true, e.events(root, i.ID))
	if !strings.Contains(string(older.Entries[0].Body), "comment 069") {
		t.Fatalf("older page starts with %s", older.Entries[0].Body)
	}
	_, _, err = e.r.Timeline(context.Background(), root, e.org, i.ID, last.NextCursor, 50, false, e.events(root, i.ID))
	_ = reason(t, err, pipeline.CodeValidation, "cursor")
	if _, ok, _ := e.r.Timeline(context.Background(), access.UserActor(id()), e.org, i.ID, "", 0, false, e.events(access.UserActor(id()), i.ID)); ok {
		t.Fatal("a stranger reads the timeline")
	}
}
