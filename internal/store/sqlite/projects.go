package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Projects of internal/issues: the port and the reads, and a project's
// members.

// liveProjectJoin restricts p (project) to live rows under a live workspace.
const liveProjectJoin = `JOIN workspace w ON w.workspace_id = p.workspace_id AND w.trash_unit_id IS NULL`

const projectCols = `p.project_id, p.workspace_id, p.name, p.key_prefix, p.next_number, p.revision,
	p.created_by, p.created_at, p.updated_at,
	(SELECT count(*) FROM issue i JOIN status s ON s.status_id = i.status_id
	  WHERE i.project_id = p.project_id AND i.trash_unit_id IS NULL AND s.category <> '` + issues.CategoryDone + `')`

func scanProject(sc scanner) (issues.Project, error) {
	var p issues.Project
	var created, updated string
	if err := sc.Scan(&p.ID, &p.WorkspaceID, &p.Name, &p.KeyPrefix, &p.NextNumber, &p.Revision,
		&p.CreatedBy, &created, &updated, &p.OpenCount); err != nil {
		return p, err
	}
	var err error
	if p.CreatedAt, err = parseTime(created); err != nil {
		return p, err
	}
	p.UpdatedAt, err = parseTime(updated)
	return p, err
}

func readProject(ctx context.Context, q Querier, orgID, where string, args ...any) (issues.Project, bool, error) {
	pr, err := scanProject(q.QueryRowContext(ctx,
		`SELECT `+projectCols+` FROM project p `+liveProjectJoin+`
		  WHERE p.org_id = ? AND p.trash_unit_id IS NULL AND `+where, append([]any{orgID}, args...)...))
	if errors.Is(err, sql.ErrNoRows) {
		return issues.Project{}, false, nil
	}
	return pr, err == nil, err
}

func (p issuesSQL) Project(ctx context.Context, id string) (issues.Project, bool, error) {
	return readProject(ctx, p.q, p.orgID, `p.project_id = ?`, id)
}

func (p issuesSQL) ProjectIDUsed(ctx context.Context, id string) (bool, error) {
	var n int
	err := p.q.QueryRowContext(ctx, `SELECT count(*) FROM project WHERE project_id = ?`, id).Scan(&n)
	return n > 0, err
}

func (p issuesSQL) PrefixTaken(ctx context.Context, prefix string) (bool, error) {
	var n int
	err := p.q.QueryRowContext(ctx, `SELECT count(*) FROM project WHERE org_id = ? AND key_prefix = ?`, p.orgID, prefix).Scan(&n)
	return n > 0, err
}

func (p issuesSQL) InsertProject(ctx context.Context, pr issues.Project, statuses []issues.Status, types []issues.IssueType) error {
	if _, err := p.q.ExecContext(ctx,
		`INSERT INTO project (org_id, project_id, workspace_id, name, key_prefix, next_number, revision, created_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, 1, 0, ?, ?, ?)`,
		p.orgID, pr.ID, pr.WorkspaceID, pr.Name, pr.KeyPrefix, pr.CreatedBy, fmtTime(pr.CreatedAt), fmtTime(pr.UpdatedAt)); err != nil {
		return issuesConstraintErr(err)
	}
	for _, s := range statuses {
		if _, err := p.q.ExecContext(ctx,
			`INSERT INTO status (org_id, status_id, project_id, name, category, rank) VALUES (?, ?, ?, ?, ?, ?)`,
			p.orgID, s.ID, pr.ID, s.Name, s.Category, s.Rank); err != nil {
			return issuesConstraintErr(err)
		}
	}
	for _, t := range types {
		if _, err := p.q.ExecContext(ctx,
			`INSERT INTO issue_type (org_id, type_id, project_id, name, rank) VALUES (?, ?, ?, ?, ?)`,
			p.orgID, t.ID, pr.ID, t.Name, t.Rank); err != nil {
			return issuesConstraintErr(err)
		}
	}
	return nil
}

func (p issuesSQL) TakeNumber(ctx context.Context, projectID string) (int64, error) {
	var n int64
	err := p.q.QueryRowContext(ctx,
		`UPDATE project SET next_number = next_number + 1
		  WHERE org_id = ? AND project_id = ? RETURNING next_number - 1`, p.orgID, projectID).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("sqlite: no project %s", projectID)
	}
	return n, err
}

func (p issuesSQL) ProjectMembers(ctx context.Context, projectID string) ([]issues.Member, error) {
	pr, ok, err := p.Project(ctx, projectID)
	if err != nil || !ok {
		return nil, err
	}
	return projectMembers(ctx, p.m, p.orgID, pr.WorkspaceID, projectID, false)
}

func scanMember(row scanner) (issues.Member, error) {
	var mb issues.Member
	err := row.Scan(&mb.UserID, &mb.Username)
	return mb, err
}

// projectMembers reads, from instance.db, the users holding a role on the
// org, the workspace or the project: never root, and either the active accounts
// or the deactivated ones.
func projectMembers(ctx context.Context, m *Manager, orgID, workspaceID, projectID string, deactivated bool) ([]issues.Member, error) {
	out := []issues.Member{}
	err := m.Read(ctx, pipeline.InstanceFile(), func(q Querier) (err error) {
		out, err = queryList(ctx, q, scanMember, `
			SELECT DISTINCT u.user_id, u.username FROM grants g JOIN users u ON u.user_id = g.user_id
			 WHERE g.org_id = ?1 AND u.is_root = 0 AND (u.deactivated_at IS NOT NULL) = ?4
			   AND ((g.resource_kind = 'org' AND g.resource_id = ?1)
			     OR (g.resource_kind = 'workspace' AND g.resource_id = ?2)
			     OR (g.resource_kind = 'project' AND g.resource_id = ?3))
			 ORDER BY u.username_fold, u.user_id`, orgID, workspaceID, projectID, deactivated)
		return err
	})
	return out, err
}

func (s IssuesStore) Projects(ctx context.Context, orgID, workspaceID, after string, limit int) ([]issues.Project, error) {
	var out []issues.Project
	err := s.read(ctx, orgID, func(q Querier) (err error) {
		out, err = queryRows(ctx, q, scanProject,
			`SELECT `+projectCols+` FROM project p `+liveProjectJoin+`
			  WHERE p.org_id = ? AND p.workspace_id = ? AND p.trash_unit_id IS NULL
			    AND (? = '' OR (p.created_at, p.project_id) > (SELECT created_at, project_id FROM project WHERE project_id = ?))
			  ORDER BY p.created_at, p.project_id LIMIT ?`, orgID, workspaceID, after, after, limit)
		return err
	})
	return out, err
}

func (s IssuesStore) Project(ctx context.Context, orgID, projectID string) (pr issues.Project, ok bool, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		pr, ok, err = readProject(ctx, q, orgID, `p.project_id = ?`, projectID)
		return err
	})
	return pr, ok, err
}

func (s IssuesStore) ProjectByPrefix(ctx context.Context, orgID, prefix string) (pr issues.Project, ok bool, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		pr, ok, err = readProject(ctx, q, orgID, `p.key_prefix = ?`, prefix)
		return err
	})
	return pr, ok, err
}

func (s IssuesStore) ProjectMembers(ctx context.Context, orgID, workspaceID, projectID string) ([]issues.Member, error) {
	return projectMembers(ctx, s.m, orgID, workspaceID, projectID, false)
}

func (s IssuesStore) DeactivatedMembers(ctx context.Context, orgID, workspaceID, projectID string) ([]issues.Member, error) {
	return projectMembers(ctx, s.m, orgID, workspaceID, projectID, true)
}
