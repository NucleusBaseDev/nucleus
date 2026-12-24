package mcp_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite"
)

// orgExec runs a statement on the space's org file.
func (s *space) orgExec(query string, a ...any) {
	s.t.Helper()
	ctx := context.Background()
	tx, err := s.m.Begin(ctx, pipeline.OrgFile(s.org))
	if err != nil {
		s.t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Port(testSQL).(sqlite.Querier).ExecContext(ctx, query, a...); err != nil {
		s.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		s.t.Fatal(err)
	}
}

// Section edits, criterion ticks and section links by heading.

// topBlocks is the stored JSON of each top-level block of a tree, by id.
func (s *space) topBlocks(query, id string) map[string]string {
	s.t.Helper()
	var raw string
	s.sql(query, func(sc interface{ Scan(...any) error }) { _ = sc.Scan(&raw) }, id)
	var tree struct {
		Content []json.RawMessage `json:"content"`
	}
	if err := json.Unmarshal([]byte(raw), &tree); err != nil {
		s.t.Fatal(err)
	}
	out := map[string]string{}
	for _, b := range tree.Content {
		var n struct {
			Attrs struct {
				ID string `json:"id"`
			} `json:"attrs"`
		}
		_ = json.Unmarshal(b, &n)
		out[n.Attrs.ID] = string(b)
	}
	return out
}

const pageQuery = `SELECT content FROM page WHERE page_id = ?`
const issueQuery = `SELECT description FROM issue WHERE issue_id = ?`

// Matrix: replace a page section. Acceptance: sections A and C are
// byte-identical after B is replaced.
func TestUpdateSection(t *testing.T) {
	s := newSpace(t)
	id := s.page(s.home, "Spec", "# A\n\nAlpha.\n\n# B\n\nBeta.\n\n- one\n\n# C\n\nGamma.\n")
	before := s.topBlocks(pageQuery, id)
	read := s.ok("kb_read_section", args{"pageId": id, "section": "B"})
	b := read.obj("section").str("id")

	got := s.ok("kb_update_section", args{"pageId": id, "section": "b", "markdown": "# B\n\nBeta, edited.\n\n- one\n",
		"baseContentRevision": 1})
	if got.num("contentRevision") != 2 || got.num("revision") != 2 || got["warnings"] != nil {
		t.Fatalf("update = %+v", got)
	}
	after := s.topBlocks(pageQuery, id)
	changed := 0
	for blockID, was := range before {
		if after[blockID] != was {
			changed++
		}
	}
	if len(after) != len(before) || changed != 1 || after[b] != before[b] {
		t.Errorf("%d of %d top-level blocks changed; the heading kept: %v", changed, len(before), after[b] == before[b])
	}
	if md := s.ok("kb_read_page", args{"pageId": id}).str("markdown"); md != "# A\n\nAlpha.\n\n# B\n\nBeta, edited.\n\n- one\n\n# C\n\nGamma.\n" {
		t.Errorf("page = %q", md)
	}
	if v := s.versions(id); !slices.Equal(v, []string{"agent Vipin (claude-code)", "agent Vipin (claude-code)"}) {
		t.Errorf("versions = %q", v)
	}
	// The same section again changes nothing.
	if same := s.ok("kb_update_section", args{"pageId": id, "section": b, "markdown": "# B\n\nBeta, edited.\n\n- one\n",
		"baseContentRevision": 2}); same.num("contentRevision") != 2 || same.num("revision") != 2 {
		t.Errorf("unchanged = %+v", same)
	}

	checkStaleSection(t, s, id, b)

	// Rename, then delete.
	s.ok("kb_update_section", args{"pageId": id, "section": "B", "markdown": "# Policy\n\nBeta, edited.\n\n- one\n", "baseContentRevision": 2})
	if s.topBlocks(pageQuery, id)[b] == "" {
		t.Error("the renamed heading lost its id")
	}
	s.ok("kb_update_section", args{"pageId": id, "section": "Policy", "markdown": "", "baseContentRevision": 3})
	if md := s.ok("kb_read_page", args{"pageId": id}).str("markdown"); md != "# A\n\nAlpha.\n\n# C\n\nGamma.\n" {
		t.Errorf("deleted = %q", md)
	}

	checkSectionRefusals(t, s, id)

	// Insert after a section, and at the end ("end" in any case).
	s.ok("kb_update_section", args{"pageId": id, "section": "New", "after": "A", "markdown": "## New\n\nText.\n", "baseContentRevision": 4})
	s.ok("kb_update_section", args{"pageId": id, "section": "Last", "after": " End ", "markdown": "# Last\n", "baseContentRevision": 5})
	if md := s.ok("kb_read_page", args{"pageId": id}).str("markdown"); md != "# A\n\nAlpha.\n\n## New\n\nText.\n\n# C\n\nGamma.\n\n# Last\n" {
		t.Errorf("inserted = %q", md)
	}
}

// checkStaleSection writes section B (its heading's id b) on an old revision.
func checkStaleSection(t *testing.T, s *space, id, b string) {
	t.Helper()
	// Stale: only the section, at its latest.
	e := s.refused(pipeline.CodeStaleRevision, "kb_update_section", args{"pageId": id, "section": "B", "markdown": "# B\n",
		"baseContentRevision": 1})
	if e.Details["contentRevision"] != float64(2) || e.Details["markdown"] != "# B\n\nBeta, edited.\n\n- one\n" ||
		result(e.Details).obj("section").str("id") != b || e.Details["content"] != nil {
		t.Errorf("stale = %+v", e.Details)
	}
	// ... or the whole page when the section is gone.
	e = s.refused(pipeline.CodeStaleRevision, "kb_update_section", args{"pageId": id, "section": "Gone", "markdown": "# Gone\n",
		"baseContentRevision": 1})
	if e.Details["section"] != nil || !strings.HasPrefix(e.Details["markdown"].(string), "# A\n") {
		t.Errorf("stale, section gone = %+v", e.Details)
	}
}

// checkSectionRefusals: refused section writes, which change nothing.
func checkSectionRefusals(t *testing.T, s *space, id string) {
	t.Helper()
	e := s.refused(pipeline.CodeValidation, "kb_update_section", args{"pageId": id, "section": "A", "markdown": "- a", "baseContentRevision": 4})
	if e.Details["reason"] != "section_heading" {
		t.Errorf("not a heading = %+v", e.Details)
	}
	e = s.refused(pipeline.CodeValidation, "kb_update_section", args{"pageId": id, "section": "New", "markdown": "# New\n", "baseContentRevision": 4})
	if e.Details["reason"] != "section_missing" || len(result(e.Details).list("candidates")) != 2 {
		t.Errorf("missing = %+v", e.Details)
	}
	e = s.refused(pipeline.CodeValidation, "kb_update_section", args{"pageId": id, "section": "New", "after": "Nope",
		"markdown": "# New\n", "baseContentRevision": 4})
	if e.Details["reason"] != "section_missing" {
		t.Errorf("after missing = %+v", e.Details)
	}
	s.refused(pipeline.CodeValidation, "kb_update_section", args{"pageId": id, "section": "", "markdown": "# A\n", "baseContentRevision": 4})

	// after names a new section only.
	e = s.refused(pipeline.CodeValidation, "kb_update_section", args{"pageId": id, "section": "C", "after": "A",
		"markdown": "# C\n", "baseContentRevision": 4})
	if e.Details["reason"] != "section_exists" {
		t.Errorf("after an existing section = %+v", e.Details)
	}
}

// Matrix: section links by heading, from pages and issues.
func TestSectionLinksByHeading(t *testing.T) {
	s := newSpace(t)
	ops := s.folder(s.home, "Ops")
	runbook := s.page(ops, "Runbook", "# Deploy\n\nSteps.\n")
	deploy := s.ok("kb_read_page", args{"pageId": runbook}).list("sections")[0].str("id")

	id := s.page(s.home, "Plan", "# Rules\n\nSee [deploy](nucleus://page/Ops/Runbook#Deploy) and [rules](#Rules).\n")
	rules := s.ok("kb_read_page", args{"pageId": id}).list("sections")[0].str("id")
	links := inline(s.pageTree(id), "sectionLink")
	if len(links) != 2 || links[0].Attrs["pageId"] != runbook || links[0].Attrs["blockId"] != deploy ||
		links[1].Attrs["pageId"] != id || links[1].Attrs["blockId"] != rules {
		t.Errorf("links = %+v", links)
	}
	// Unresolved: a plain link and a warning.
	got := s.ok("kb_update_section", args{"pageId": id, "section": "Rules", "baseContentRevision": 1,
		"markdown": "# Rules\n\n[a](nucleus://page/Ops/Runbook#Nope), [b](#Nope) and [c](#Rules).\n"})
	warnings, _ := got["warnings"].([]any)
	if len(warnings) != 2 || warnings[0] != "unresolved_link:nucleus://page/Ops/Runbook#Nope" || warnings[1] != "unresolved_link:#Nope" {
		t.Errorf("warnings = %v", got["warnings"])
	}
	if links := inline(s.pageTree(id), "sectionLink"); len(links) != 1 || links[0].Attrs["blockId"] != rules {
		t.Errorf("links = %+v", links)
	}

	// A trashed target page: a plain link and a warning.
	gone := s.page(ops, "Gone", "# Deploy\n")
	s.orgExec(`UPDATE page SET trash_unit_id = ? WHERE page_id = ?`, gone, gone)
	href := "nucleus://page/" + gone + "#Deploy"
	got = s.ok("kb_update_section", args{"pageId": id, "section": "Rules", "baseContentRevision": 2,
		"markdown": "# Rules\n\n[t](" + href + ")\n"})
	if warnings, _ := got["warnings"].([]any); len(warnings) != 1 || warnings[0] != "unresolved_link:"+href {
		t.Errorf("trashed target warnings = %v", got["warnings"])
	}
	if links := inline(s.pageTree(id), "sectionLink"); len(links) != 0 ||
		!strings.Contains(s.ok("kb_read_page", args{"pageId": id}).str("markdown"), "[t]("+href+")") {
		t.Errorf("trashed target links = %+v", links)
	}

	// From an issue: by heading, but no same-page link.
	issue := s.ok("issue_create", args{"projectId": s.project, "title": "t",
		"description": "# Goal\n\n[deploy](nucleus://page/Ops/Runbook#deploy) and [goal](#Goal).\n"})
	links = inline(s.tree(issueQuery, issue.str("issueId")), "sectionLink")
	if len(links) != 1 || links[0].Attrs["blockId"] != deploy {
		t.Errorf("issue links = %+v", links)
	}
	if warnings, _ := issue["warnings"].([]any); len(warnings) != 1 || warnings[0] != "unresolved_link:#Goal" {
		t.Errorf("issue warnings = %v", issue["warnings"])
	}
}

// Matrix: issue sections, and a missing one inserted in standard order.
func TestIssueSections(t *testing.T) {
	s := newSpace(t)
	issue := s.ok("issue_create", args{"projectId": s.project, "title": "t",
		"description": "## Problem\n\nBroken.\n\n## Acceptance criteria\n\n- [ ] works\n"})
	id := issue.str("issueId")
	got := s.ok("issue_read_section", args{"key": "BLD-1", "section": "problem"})
	if got.str("markdown") != "## Problem\n\nBroken.\n" || got.num("contentRevision") != 1 || got.str("key") != "BLD-1" ||
		got.str("issueId") != id || got.obj("section").str("text") != "Problem" {
		t.Errorf("read = %+v", got)
	}
	e := s.refused(pipeline.CodeValidation, "issue_read_section", args{"key": "BLD-1", "section": "Nope"})
	if e.Details["reason"] != "section_missing" || len(result(e.Details).list("candidates")) != 2 {
		t.Errorf("missing = %+v", e.Details)
	}
	s.refused(pipeline.CodeNotFound, "issue_read_section", args{"key": "BLD-9", "section": "Problem"})

	before := s.topBlocks(issueQuery, id)
	up := s.ok("issue_update_section", args{"key": "BLD-1", "section": "Problem", "markdown": "## Problem\n\nStill broken.\n",
		"baseContentRevision": 1})
	if up.num("contentRevision") != 2 {
		t.Fatalf("update = %+v", up)
	}
	after := s.topBlocks(issueQuery, id)
	for blockID, was := range before {
		if strings.Contains(was, "Broken.") {
			continue
		}
		if after[blockID] != was {
			t.Errorf("block outside the section changed: %s", after[blockID])
		}
	}
	s.ok("issue_update_section", args{"key": "BLD-1", "section": "Goal", "markdown": "## Goal\n\nFix it.\n", "baseContentRevision": 2})
	s.ok("issue_update_section", args{"key": "BLD-1", "section": "Outcome", "markdown": "## Outcome\n\nDone.\n", "baseContentRevision": 3})
	s.ok("issue_update_section", args{"key": "BLD-1", "section": "Notes", "markdown": "## Notes\n", "baseContentRevision": 4})
	want := "## Problem\n\nStill broken.\n\n## Goal\n\nFix it.\n\n## Acceptance criteria\n\n- [ ] works\n\n## Outcome\n\nDone.\n\n## Notes\n"
	if md := s.ok("issue_get", args{"key": "BLD-1"}).str("description"); md != want {
		t.Errorf("description = %q", md)
	}
	checkIssueSectionRefusals(t, s, want)
	// The American spelling is the same standard section.
	s.ok("issue_update_section", args{"key": "BLD-1", "section": "Expected behavior", "markdown": "## Expected behavior\n",
		"baseContentRevision": 5})
	if md := s.ok("issue_get", args{"key": "BLD-1"}).str("description"); !strings.Contains(md,
		"Fix it.\n\n## Expected behavior\n\n## Acceptance criteria\n") {
		t.Errorf("expected behavior = %q", md)
	}
	for _, v := range s.versions(id) {
		if v != "agent Vipin (claude-code)" {
			t.Errorf("version %q", v)
		}
	}
	if n := len(s.versions(id)); n != 6 {
		t.Errorf("%d versions, want the create and five section writes", n)
	}
}

// checkIssueSectionRefusals writes sections of BLD-1, whose description is want,
// on an old revision or by a name that is no section's.
func checkIssueSectionRefusals(t *testing.T, s *space, want string) {
	t.Helper()
	e := s.refused(pipeline.CodeStaleRevision, "issue_update_section", args{"key": "BLD-1", "section": "Goal", "markdown": "## Goal\n",
		"baseContentRevision": 2})
	if e.Details["contentRevision"] != float64(5) || e.Details["markdown"] != "## Goal\n\nFix it.\n" ||
		result(e.Details).obj("section").str("text") != "Goal" {
		t.Errorf("stale = %+v", e.Details)
	}
	// Stale, and the section is gone from the latest description: all of it.
	e = s.refused(pipeline.CodeStaleRevision, "issue_update_section", args{"key": "BLD-1", "section": "Missing",
		"markdown": "## Missing\n", "baseContentRevision": 2})
	if e.Details["contentRevision"] != float64(5) || e.Details["markdown"] != want || e.Details["section"] != nil {
		t.Errorf("stale, section gone = %+v", e.Details)
	}
	// A block id or a path that names nothing is refused, not added.
	for _, ref := range []string{"Goal > Scope", "019a0000-0000-7000-8000-0000000000ff"} {
		e = s.refused(pipeline.CodeValidation, "issue_update_section", args{"key": "BLD-1", "section": ref,
			"markdown": "## Scope\n", "baseContentRevision": 5})
		if e.Details["reason"] != "section_missing" {
			t.Errorf("%s = %+v", ref, e.Details)
		}
	}
}

// Matrix: tick criteria. Acceptance: setting an already-set item writes
// nothing and bumps nothing.
func TestCheckCriterion(t *testing.T) {
	s := newSpace(t)
	id := s.ok("issue_create", args{"projectId": s.project, "title": "t",
		"description": "## Goal\n\n- [ ] not a criterion\n\n## Acceptance criteria\n\n- [ ] First\n- [x] Tests cover it\n- [ ] Third\n"}).str("issueId")
	created := s.versions(id)
	got := s.ok("issue_check_criterion", args{"key": "BLD-1", "items": []args{{"n": 1}, {"text": "tests  COVER it"}}, "checked": true})
	if got.num("contentRevision") != 2 || got.num("revision") != 2 {
		t.Fatalf("tick = %+v", got)
	}
	if v := s.versions(id); len(v) != len(created)+1 || v[len(v)-1] != "agent Vipin (claude-code)" {
		t.Errorf("versions = %q, were %q", v, created)
	}
	want := "## Goal\n\n- [ ] not a criterion\n\n## Acceptance criteria\n\n- [x] First\n- [x] Tests cover it\n- [ ] Third\n"
	if md := s.ok("issue_get", args{"key": "BLD-1"}).str("description"); md != want {
		t.Errorf("description = %q", md)
	}
	versions := len(s.versions(id))
	// Already set: nothing is written.
	if again := s.ok("issue_check_criterion", args{"key": "BLD-1", "items": []args{{"n": 1}, {"n": 2}}, "checked": true}); again.num("contentRevision") != 2 || again.num("revision") != 2 {
		t.Errorf("no-op = %+v", again)
	}
	if len(s.versions(id)) != versions {
		t.Error("a no-op tick made a version")
	}
	// No base revision: it applies to the latest description.
	s.ok("issue_update_section", args{"key": "BLD-1", "section": "Goal", "markdown": "## Goal\n\nChanged.\n", "baseContentRevision": 2})
	s.ok("issue_check_criterion", args{"key": "BLD-1", "items": []args{{"n": 1}}, "checked": false})
	if md := s.ok("issue_get", args{"key": "BLD-1"}).str("description"); !strings.Contains(md, "Changed.") || !strings.Contains(md, "- [ ] First") {
		t.Errorf("description = %q", md)
	}
	// Unknown: refused with the items.
	e := s.refused(pipeline.CodeValidation, "issue_check_criterion", args{"key": "BLD-1", "items": []args{{"n": 9}}, "checked": true})
	if items := result(e.Details).list("items"); e.Details["reason"] != "item_missing" || len(items) != 3 || items[1].str("text") != "Tests cover it" {
		t.Errorf("unknown = %+v", e.Details)
	}
	// Another section; and the whole description of an issue without criteria.
	e = s.refused(pipeline.CodeValidation, "issue_check_criterion", args{"key": "BLD-1", "section": "Goal",
		"items": []args{{"text": "First"}}, "checked": true})
	if e.Details["reason"] != "item_missing" || len(result(e.Details).list("items")) != 0 {
		t.Errorf("other section = %+v", e.Details)
	}
	plain := s.ok("issue_create", args{"projectId": s.project, "title": "u", "description": "- [ ] a\n- [ ] b\n"})
	s.ok("issue_check_criterion", args{"key": plain.str("key"), "items": []args{{"n": 2}}, "checked": true})
	if md := s.ok("issue_get", args{"key": plain.str("key")}).str("description"); md != "- [ ] a\n- [x] b\n" {
		t.Errorf("whole description = %q", md)
	}
	s.refused(pipeline.CodeValidation, "issue_check_criterion", args{"key": "BLD-1", "items": []args{}, "checked": true})
	s.refused(pipeline.CodeValidation, "issue_check_criterion", args{"key": "BLD-1", "items": []args{{"n": 1}}})
}
