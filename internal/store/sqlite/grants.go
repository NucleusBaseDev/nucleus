package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Accounts and grants in instance.db (AD-3, AD-4), and the org-file lookup
// access uses to resolve a target's containers.

var _ org.GrantPort = orgInstanceSQL{}

func (p orgInstanceSQL) InsertUser(ctx context.Context, u org.User, fold, createdBy string, at time.Time) error {
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO users (user_id, username, username_fold, password_hash, is_root, created_at, created_by) VALUES (?, ?, ?, ?, 0, ?, ?)`,
		u.ID, u.Username, fold, u.PasswordHash, fmtTime(at), createdBy)
	if err != nil && strings.Contains(err.Error(), "users.username_fold") {
		return org.UsernameTaken()
	}
	return err
}

const grantCols = `g.user_id, u.username, g.org_id, g.resource_kind, g.resource_id, g.role, g.granted_by, g.created_at`

func scanGrant(sc interface{ Scan(...any) error }) (org.GrantRow, error) {
	var g org.GrantRow
	var at string
	if err := sc.Scan(&g.UserID, &g.Username, &g.OrgID, &g.Kind, &g.ID, &g.Role, &g.GrantedBy, &at); err != nil {
		return g, err
	}
	var err error
	g.CreatedAt, err = parseTime(at)
	return g, err
}

func (p orgInstanceSQL) Grant(ctx context.Context, userID, kind, id string) (org.GrantRow, bool, error) {
	g, err := scanGrant(p.q.QueryRowContext(ctx, `SELECT `+grantCols+`
		  FROM grants g JOIN users u ON u.user_id = g.user_id
		 WHERE g.user_id = ? AND g.resource_kind = ? AND g.resource_id = ?`, userID, kind, id))
	if errors.Is(err, sql.ErrNoRows) {
		return org.GrantRow{}, false, nil
	}
	return g, err == nil, err
}

func (p orgInstanceSQL) PutGrant(ctx context.Context, g org.GrantRow) error {
	_, err := p.q.ExecContext(ctx, `
		INSERT INTO grants (user_id, org_id, resource_kind, resource_id, role, granted_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (user_id, resource_kind, resource_id)
		DO UPDATE SET role = excluded.role, granted_by = excluded.granted_by, created_at = excluded.created_at`,
		g.UserID, g.OrgID, g.Kind, g.ID, g.Role, g.GrantedBy, fmtTime(g.CreatedAt))
	return err
}

func (p orgInstanceSQL) DeleteGrant(ctx context.Context, userID, kind, id string) error {
	_, err := p.q.ExecContext(ctx,
		`DELETE FROM grants WHERE user_id = ? AND resource_kind = ? AND resource_id = ?`, userID, kind, id)
	return err
}

func (p orgInstanceSQL) ResourceExists(ctx context.Context, orgID, kind, id string) (bool, error) {
	refs, found, err := ancestry{p.m}.containers(ctx, orgID, kind, id)
	if err != nil || !found {
		return false, err
	}
	// The resource itself must be live, not only its workspace.
	for _, r := range refs {
		if r.Kind == kind && r.ID == id {
			return true, nil
		}
	}
	return false, nil
}

// ---- read side --------------------------------------------------------------

func (s OrgStore) UserByID(ctx context.Context, id string) (org.User, bool, error) {
	var u org.User
	var found bool
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		var err error
		u, found, err = scanUser(q.QueryRowContext(ctx, `SELECT `+userCols+` FROM users WHERE user_id = ?`, id))
		return err
	})
	return u, found, err
}

func (s OrgStore) Users(ctx context.Context) ([]org.UserRow, error) {
	var out []org.UserRow
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		rows, err := q.QueryContext(ctx, `
			SELECT u.user_id, u.username, u.is_root, u.deactivated_at IS NOT NULL, u.can_create_org, u.created_at, COALESCE(u.created_by, ''),
			       EXISTS (SELECT 1 FROM grants g JOIN org_registry r ON r.org_id = g.org_id AND r.status = 'active'
			                WHERE g.user_id = u.user_id)
			  FROM users u ORDER BY u.is_root DESC, u.created_at, u.user_id`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var u org.UserRow
			var at string
			if err := rows.Scan(&u.ID, &u.Username, &u.Root, &u.Deactivated, &u.CreatesOrgs, &at, &u.CreatedBy, &u.HasRole); err != nil {
				return err
			}
			if u.CreatedAt, err = parseTime(at); err != nil {
				return err
			}
			out = append(out, u)
		}
		return rows.Err()
	})
	return out, err
}

// userGrants reads a user's grants in active organizations.
func userGrants(ctx context.Context, q Querier, userID string) ([]org.Grant, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT g.org_id, g.resource_kind, g.resource_id, g.role
		  FROM grants g JOIN org_registry r ON r.org_id = g.org_id AND r.status = 'active'
		 WHERE g.user_id = ?`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []org.Grant
	for rows.Next() {
		var g org.Grant
		var role string
		if err := rows.Scan(&g.OrgID, &g.Kind, &g.ID, &role); err != nil {
			return nil, err
		}
		r, ok := org.ParseRole(role)
		if !ok {
			continue
		}
		g.Role = r
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s OrgStore) Grants(ctx context.Context, userID string) ([]org.Grant, error) {
	var out []org.Grant
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		var err error
		out, err = userGrants(ctx, q, userID)
		return err
	})
	return out, err
}

func (s OrgStore) OrgGrants(ctx context.Context, orgID string) ([]org.GrantRow, error) {
	var out []org.GrantRow
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		rows, err := q.QueryContext(ctx, `SELECT `+grantCols+`
			  FROM grants g JOIN users u ON u.user_id = g.user_id
			 WHERE g.org_id = ? AND u.is_root = 0 AND u.deactivated_at IS NULL
			 ORDER BY g.created_at, g.user_id`, orgID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			g, err := scanGrant(rows)
			if err != nil {
				return err
			}
			out = append(out, g)
		}
		return rows.Err()
	})
	return out, err
}

func (s OrgStore) Ancestry() org.Ancestry { return ancestry{s.m} }

// ---- ancestry ---------------------------------------------------------------

// ancestry resolves a resource's grant-bearing containers (AD-4 resource
// graph: workspace → project, workspace → KB → folders and pages) with one
// org-file query. Trashed workspaces and projects are left out, so grants on
// them never apply.
type ancestry struct{ m *Manager }

func (a ancestry) Containers(orgID, kind, id string) ([]org.ResourceRef, bool, error) {
	return a.containers(context.Background(), orgID, kind, id)
}

func (a ancestry) containers(ctx context.Context, orgID, kind, id string) ([]org.ResourceRef, bool, error) {
	if !orgIDPattern.MatchString(orgID) || !orgIDPattern.MatchString(id) {
		return nil, false, nil
	}
	var query string
	switch kind {
	case org.ResourceWorkspace:
		query = `SELECT '', '', workspace_id FROM workspace WHERE workspace_id = ? AND trash_unit_id IS NULL`
	case org.ResourceKB:
		query = `SELECT k.kb_id, '', w.workspace_id FROM kb k JOIN workspace w ON w.workspace_id = k.workspace_id
			WHERE k.kb_id = ? AND w.trash_unit_id IS NULL`
	case "folder":
		query = `SELECT k.kb_id, '', w.workspace_id FROM folder f JOIN kb k ON k.kb_id = f.kb_id
			JOIN workspace w ON w.workspace_id = k.workspace_id
			WHERE f.folder_id = ? AND w.trash_unit_id IS NULL`
	case "page":
		query = `SELECT k.kb_id, '', w.workspace_id FROM page p JOIN kb k ON k.workspace_id = p.workspace_id
			JOIN workspace w ON w.workspace_id = p.workspace_id
			WHERE p.page_id = ? AND w.trash_unit_id IS NULL`
	case org.ResourceProject:
		query = `SELECT '', CASE WHEN p.trash_unit_id IS NULL THEN p.project_id ELSE '' END, w.workspace_id
			FROM project p JOIN workspace w ON w.workspace_id = p.workspace_id
			WHERE p.project_id = ? AND w.trash_unit_id IS NULL`
	case "issue":
		query = `SELECT '', CASE WHEN p.trash_unit_id IS NULL THEN p.project_id ELSE '' END, w.workspace_id
			FROM issue i JOIN project p ON p.project_id = i.project_id
			JOIN workspace w ON w.workspace_id = p.workspace_id
			WHERE i.issue_id = ? AND w.trash_unit_id IS NULL`
	default:
		return nil, false, nil
	}
	var kbID, projectID, wsID string
	found := false
	err := a.m.Read(ctx, pipeline.OrgFile(orgID), func(q Querier) error {
		err := q.QueryRowContext(ctx, query, id).Scan(&kbID, &projectID, &wsID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		found = err == nil
		return err
	})
	var pe *pipeline.Error
	if errors.As(err, &pe) && pe.Code == pipeline.CodeNotFound {
		return nil, false, nil
	}
	if err != nil || !found {
		return nil, false, err
	}
	refs := []org.ResourceRef{{Kind: org.ResourceWorkspace, ID: wsID}}
	if kbID != "" {
		refs = append(refs, org.ResourceRef{Kind: org.ResourceKB, ID: kbID})
	}
	if projectID != "" {
		refs = append(refs, org.ResourceRef{Kind: org.ResourceProject, ID: projectID})
	}
	return refs, true, nil
}
