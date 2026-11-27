package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Unique failures that reach the indexes map to the handlers' conflicts by
// extended result code and index; the schema keeps an issue's status and
// type inside its project and its priority in the known set.
func TestIssuesConstraints(t *testing.T) {
	ctx := context.Background()
	m := open(t, Options{})
	orgID, ws := uuid.NewV7().String(), uuid.NewV7().String()
	if err := m.CreateOrgFile(ctx, orgID); err != nil {
		t.Fatal(err)
	}
	ptx, err := m.Begin(ctx, pipeline.OrgFile(orgID))
	if err != nil {
		t.Fatal(err)
	}
	defer ptx.Rollback()
	q := ptx.(*tx).sql
	for _, s := range []string{
		`INSERT INTO org (org_id, name, created_by, created_at) VALUES ('` + orgID + `', 'Acme', 'r', 'x')`,
		`INSERT INTO workspace (org_id, workspace_id, name, created_by, created_at) VALUES ('` + orgID + `', '` + ws + `', 'Acme', 'r', 'x')`,
	} {
		if _, err := q.ExecContext(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	p := ptx.Port(issues.PortIssues).(issues.Port)
	now := time.Now()
	project := func(prefix string) (issues.Project, []issues.Status, []issues.IssueType) {
		pr := issues.Project{ID: uuid.NewV7().String(), WorkspaceID: ws, Name: "P", KeyPrefix: prefix, CreatedBy: "r", CreatedAt: now, UpdatedAt: now}
		st := []issues.Status{{ID: uuid.NewV7().String(), Name: "Todo", Category: issues.CategoryUnstarted, Rank: "a0"}}
		ty := []issues.IssueType{{ID: uuid.NewV7().String(), Name: "Task", Rank: "a0"}}
		return pr, st, ty
	}
	reason := func(err error) string {
		var pe *pipeline.Error
		if !errors.As(err, &pe) || pe.Code != pipeline.CodeConflict {
			t.Fatalf("err = %v, want conflict", err)
		}
		return pe.Details["reason"].(string)
	}

	a, ast, aty := project("AAA")
	if err := p.InsertProject(ctx, a, ast, aty); err != nil {
		t.Fatal(err)
	}
	b, bst, bty := project("AAA")
	if r := reason(p.InsertProject(ctx, b, bst, bty)); r != "prefix_taken" {
		t.Fatalf("prefix clash = %s", r)
	}
	c, _, cty := project("CCC")
	if r := reason(p.InsertProject(ctx, c, ast, cty)); r != "id_taken" {
		t.Fatalf("status id clash = %s", r)
	}
	d, dst, dty := project("DDD")
	if err := p.InsertProject(ctx, d, dst, dty); err != nil {
		t.Fatal(err)
	}

	issue := issues.Issue{ID: uuid.NewV7().String(), ProjectID: a.ID, Number: 1, Title: "x", StatusID: ast[0].ID, TypeID: aty[0].ID,
		Priority: issues.PriorityNone, CreatedBy: "r", CreatedAt: now, UpdatedAt: now}
	if err := p.InsertIssue(ctx, issue, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	again := issue
	again.Number = 9
	if r := reason(p.InsertIssue(ctx, again, []byte(`{}`))); r != "id_taken" {
		t.Fatalf("issue id clash = %s", r)
	}
	// Another project's status or type, and an unknown priority, are refused by the schema.
	for name, mut := range map[string]func(*issues.Issue){
		"status":   func(i *issues.Issue) { i.StatusID = dst[0].ID },
		"type":     func(i *issues.Issue) { i.TypeID = dty[0].ID },
		"priority": func(i *issues.Issue) { i.Priority = "whenever" },
	} {
		bad := issue
		bad.ID, bad.Number = uuid.NewV7().String(), 2
		mut(&bad)
		if err := p.InsertIssue(ctx, bad, []byte(`{}`)); err == nil {
			t.Errorf("%s outside the rules was stored", name)
		}
	}
}
