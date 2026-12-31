package sqlite

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// oldClaimsFile is an org file from before claims: open project p in
// workspace w, project gone in the trash, and the attribute "Claimed by".
func oldClaimsFile(t *testing.T) *sql.DB {
	t.Helper()
	ms, err := migrations(pipeline.FileOrg)
	if err != nil {
		t.Fatal(err)
	}
	db := newFile(t)
	if err := applyMigrations(t.Context(), db, pipeline.FileOrg, ms[:1], goSteps[pipeline.FileOrg]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO org (org_id, name, created_by, created_at) VALUES ('o', 'Acme', 'u', '2026-01-01T00:00:00.000000000Z');
		INSERT INTO workspace (org_id, workspace_id, name, created_by, created_at) VALUES ('o', 'w', 'Main', 'u', '2026-01-01T00:00:00.000000000Z');
		INSERT INTO project (org_id, project_id, workspace_id, name, key_prefix, trash_unit_id, created_by, created_at, updated_at) VALUES
		  ('o', 'p', 'w', 'Build', 'BLD', NULL, 'u', '2026-01-01T00:00:00.000000000Z', '2026-01-01T00:00:00.000000000Z'),
		  ('o', 'gone', 'w', 'Gone', 'GON', 'unit', 'u', '2026-01-01T00:00:00.000000000Z', '2026-01-01T00:00:00.000000000Z');
		INSERT INTO status (org_id, status_id, project_id, name, category, rank) VALUES
		  ('o', 'p-open', 'p', 'Doing', 'started', 'a'), ('o', 'p-done', 'p', 'Done', 'done', 'b'), ('o', 'gone-open', 'gone', 'Doing', 'started', 'a');
		INSERT INTO issue_type (org_id, type_id, project_id, name, rank) VALUES ('o', 'p-task', 'p', 'Task', 'a'), ('o', 'gone-task', 'gone', 'Task', 'a');
		INSERT INTO attribute_def (org_id, attr_id, level, scope_id, name, type, created_by, created_at) VALUES
		  ('o', 'claimed', 'workspace', 'w', 'Claimed by', 'text', 'u', '2026-01-01T00:00:00.000000000Z'),
		  ('o', 'other', 'workspace', 'w', 'Notes', 'text', 'u', '2026-01-01T00:00:00.000000000Z')`); err != nil {
		t.Fatal(err)
	}
	return db
}

// oldIssue adds an issue, last changed on 2026-12-30, with a value of the
// attribute.
func oldIssue(t *testing.T, db *sql.DB, id, project, status, trash, attr string, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO issue (org_id, issue_id, project_id, number, title, description, status_id, type_id, trash_unit_id, created_by, created_at, updated_at)
		VALUES ('o', ?1, ?2, (SELECT count(*) + 1 FROM issue), 'T', '{}', ?2 || '-' || ?3, ?2 || '-task', NULLIF(?4, ''), 'u', '2026-01-01T00:00:00.000000000Z', '2026-12-30T10:00:00.000000000Z')`,
		id, project, status, trash); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO issue_attr (org_id, issue_id, attr_id, value) VALUES ('o', ?, ?, ?)`, id, attr, string(raw)); err != nil {
		t.Fatal(err)
	}
}

func dump(t *testing.T, db *sql.DB, query string) []string {
	t.Helper()
	rows, err := queryRows(t.Context(), db, scanText, query)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestOldClaimTextsBecomeClaims(t *testing.T) {
	const updated = "2026-12-30T10:00:00.000000000Z"
	long := strings.Repeat("x", 450)
	// want is the identifier, the place, the claim time and the last write.
	cases := []struct {
		name string
		text any
		want []string
	}{
		{"as agents wrote it", "Claude Code on MACHINE-A, my-branch, 2026-12-31 22:20 UTC", []string{"Claude Code on MACHINE-A", "my-branch", "2026-12-31T22:20:00.000000000Z", "2026-12-31T22:20:00.000000000Z"}},
		{"older than the issue's last change", "Codex on MACHINE-B, main, 2026-12-01 09:00 UTC", []string{"Codex on MACHINE-B", "main", "2026-12-01T09:00:00.000000000Z", updated}},
		{"ISO time", "Codex on MACHINE-B, main, 2026-12-31T22:20:00Z", []string{"Codex on MACHINE-B", "main", "2026-12-31T22:20:00.000000000Z", "2026-12-31T22:20:00.000000000Z"}},
		{"ISO time in a zone", "Codex on MACHINE-B, main, 2026-12-31T22:20:00+02:00", []string{"Codex on MACHINE-B", "main", "2026-12-31T20:20:00.000000000Z", "2026-12-31T20:20:00.000000000Z"}},
		{"a comma in the place", "A on B, one, two, 2026-12-31 22:20 UTC", []string{"A on B", "one, two", "2026-12-31T22:20:00.000000000Z", "2026-12-31T22:20:00.000000000Z"}},
		{"no place", "A on B, 2026-12-31 22:20 UTC", []string{"A on B", "", "2026-12-31T22:20:00.000000000Z", "2026-12-31T22:20:00.000000000Z"}},
		{"no time", "Claude Code on MACHINE-A, my-branch", []string{"Claude Code on MACHINE-A, my-branch", "", updated, updated}},
		{"a time that isn't one", "A on B, main, 2026-13-45 99:99 UTC", []string{"A on B, main, 2026-13-45 99:99 UTC", "", updated, updated}},
		{"a time to come", "A on B, main, 2999-01-01 00:00 UTC", []string{"A on B, main, 2999-01-01 00:00 UTC", "", updated, updated}},
		{"no identifier", ", main, 2026-12-31 22:20 UTC", []string{", main, 2026-12-31 22:20 UTC", "", updated, updated}},
		{"one word", "me", []string{"me", "", updated, updated}},
		{"control characters", "A\n\ton\x00 B", []string{"Aon B", "", updated, updated}},
		{"too long", long, []string{long[:200], "", updated, updated}},
		{"a long place", "A on B, " + long + ", 2026-12-31 22:20 UTC", []string{"A on B", long[:200], "2026-12-31T22:20:00.000000000Z", "2026-12-31T22:20:00.000000000Z"}},
		{"spaces", "  ", nil},
		{"empty", "", nil},
		{"a number", 12, nil},
		{"nothing", nil, nil},
	}
	db := oldClaimsFile(t)
	var want []string
	for k, c := range cases {
		id := fmt.Sprintf("%02d %s", k, c.name)
		oldIssue(t, db, id, "p", "open", "", "claimed", c.text)
		if c.want != nil {
			want = append(want, strings.Join(append([]string{id, "", "", "agent", ""}, c.want...), "|"))
		}
	}
	const text = "A on B, main, 2026-12-31 22:20 UTC"
	oldIssue(t, db, "x done", "p", "done", "", "claimed", text)
	oldIssue(t, db, "x trashed", "p", "open", "unit", "claimed", text)
	oldIssue(t, db, "x trashed project", "gone", "open", "", "claimed", text)
	oldIssue(t, db, "x another attribute", "p", "open", "", "other", text)
	const kept = `SELECT json_array(issue_id, revision, updated_at) FROM issue
		UNION ALL SELECT json_array(issue_id, attr_id, value) FROM issue_attr UNION ALL SELECT json_array(attr_id, name) FROM attribute_def`
	before := dump(t, db, kept)

	if err := migrate(t.Context(), db, pipeline.FileOrg); err != nil {
		t.Fatal(err)
	}
	got := dump(t, db, `SELECT concat_ws('|', issue_id, user_id, user_name, actor_kind, client, agent, place, claimed_at, last_write_at) FROM issue_claim ORDER BY issue_id`)
	if !slices.Equal(got, want) {
		t.Errorf("claims =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if after := dump(t, db, kept); !slices.Equal(after, before) {
		t.Errorf("the migration changed what was there:\n%v\nwas\n%v", after, before)
	}
}

func TestOldFileWithoutTheAttribute(t *testing.T) {
	db := oldClaimsFile(t)
	oldIssue(t, db, "i", "p", "open", "", "other", "A on B, main, 2026-12-31 22:20 UTC")
	if _, err := db.Exec(`DELETE FROM attribute_def WHERE attr_id = 'claimed'`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), db, pipeline.FileOrg); err != nil {
		t.Fatal(err)
	}
	if got := dump(t, db, `SELECT issue_id FROM issue_claim`); len(got) != 0 {
		t.Errorf("claims = %v", got)
	}
}
