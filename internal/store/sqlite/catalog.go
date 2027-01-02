package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// A project's catalog: statuses, issue types and labels.

// catalogTable maps a catalog kind to its table and id column.
func catalogTable(kind string) (table, idCol string) {
	switch kind {
	case issues.CatalogStatus:
		return "status", "status_id"
	case issues.CatalogType:
		return "issue_type", "type_id"
	case issues.CatalogLabel:
		return "label", "label_id"
	}
	panic(fmt.Sprintf("sqlite: unknown catalog kind %q", kind))
}

func scanLabel(row scanner) (issues.Label, error) {
	var l issues.Label
	err := row.Scan(&l.ID, &l.ProjectID, &l.Name, &l.Color)
	return l, err
}

func readLabels(ctx context.Context, q Querier, orgID, projectID string) ([]issues.Label, error) {
	return queryList(ctx, q, scanLabel,
		`SELECT label_id, project_id, name, color FROM label
		  WHERE org_id = ? AND project_id = ? ORDER BY name COLLATE NOCASE, label_id`, orgID, projectID)
}

func (p issuesSQL) Labels(ctx context.Context, projectID string) ([]issues.Label, error) {
	return readLabels(ctx, p.q, p.orgID, projectID)
}

func (s IssuesStore) Labels(ctx context.Context, orgID, projectID string) (out []issues.Label, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		out, err = readLabels(ctx, q, orgID, projectID)
		return err
	})
	if out == nil {
		out = []issues.Label{}
	}
	return out, err
}

func (p issuesSQL) InsertStatus(ctx context.Context, st issues.Status) error {
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO status (org_id, status_id, project_id, name, category, rank) VALUES (?, ?, ?, ?, ?, ?)`,
		p.orgID, st.ID, st.ProjectID, st.Name, st.Category, st.Rank)
	return issuesConstraintErr(err)
}

func (p issuesSQL) InsertType(ctx context.Context, t issues.IssueType) error {
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO issue_type (org_id, type_id, project_id, name, rank) VALUES (?, ?, ?, ?, ?)`,
		p.orgID, t.ID, t.ProjectID, t.Name, t.Rank)
	return issuesConstraintErr(err)
}

func (p issuesSQL) InsertLabel(ctx context.Context, l issues.Label, by string, at time.Time) error {
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO label (org_id, label_id, project_id, name, color, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		p.orgID, l.ID, l.ProjectID, l.Name, l.Color, by, fmtTime(at))
	return issuesConstraintErr(err)
}

func (p issuesSQL) CatalogIDUsed(ctx context.Context, kind, id string) (bool, error) {
	table, col := catalogTable(kind)
	var n int
	err := p.q.QueryRowContext(ctx, `SELECT count(*) FROM `+table+` WHERE `+col+` = ?`, id).Scan(&n)
	return n > 0, err
}

func (p issuesSQL) RenameCatalog(ctx context.Context, kind, id, name string) error {
	table, col := catalogTable(kind)
	_, err := p.q.ExecContext(ctx, `UPDATE `+table+` SET name = ? WHERE org_id = ? AND `+col+` = ?`, name, p.orgID, id)
	return err
}

var _ issues.StatusWaitsPort = issuesSQL{}

func (p issuesSQL) SetStatusWaits(ctx context.Context, statusID string, waits bool) error {
	return p.exec(ctx, `UPDATE status SET waits_for_person = ? WHERE org_id = ? AND status_id = ?`, waits, p.orgID, statusID)
}

func (p issuesSQL) SetCatalogOrder(ctx context.Context, kind string, ids []string) error {
	table, col := catalogTable(kind)
	for i, id := range ids {
		if _, err := p.q.ExecContext(ctx, `UPDATE `+table+` SET rank = ? WHERE org_id = ? AND `+col+` = ?`,
			fmt.Sprintf("r%04d", i), p.orgID, id); err != nil {
			return err
		}
	}
	return nil
}

var _ issues.CatalogMovePort = issuesSQL{}

func scanCatalogUser(row scanner) (issues.CatalogUser, error) {
	var u issues.CatalogUser
	var claim sql.NullString
	if err := row.Scan(&u.IssueID, &u.Trashed, &claim); err != nil {
		return u, err
	}
	var err error
	u.Claim, err = readClaim(claim)
	return u, err
}

// issueUses is the column of an issue that holds its status or type.
func issueUses(kind string) string {
	_, col := catalogTable(kind)
	return col
}

func (p issuesSQL) CatalogUsers(ctx context.Context, projectID, kind, id string) ([]issues.CatalogUser, error) {
	return queryRows(ctx, p.q, scanCatalogUser,
		`SELECT i.issue_id, i.trash_unit_id IS NOT NULL, (SELECT `+claimJSON+` FROM issue_claim c WHERE c.issue_id = i.issue_id)
		   FROM issue i WHERE i.org_id = ? AND i.project_id = ? AND i.`+issueUses(kind)+` = ? ORDER BY i.number`, p.orgID, projectID, id)
}

func (p issuesSQL) MoveCatalog(ctx context.Context, projectID, kind, from, to string) error {
	col := issueUses(kind)
	_, err := p.q.ExecContext(ctx, `UPDATE issue SET `+col+` = ? WHERE org_id = ? AND project_id = ? AND `+col+` = ?`, to, p.orgID, projectID, from)
	return err
}

func (p issuesSQL) StampStatus(ctx context.Context, projectID, statusID string, changedAt, doneAt *time.Time) error {
	_, err := p.q.ExecContext(ctx, `UPDATE issue SET status_changed_at = ?, done_at = ? WHERE org_id = ? AND project_id = ? AND status_id = ?`,
		nullTime(changedAt), nullTime(doneAt), p.orgID, projectID, statusID)
	return err
}

func (p issuesSQL) ClearClaims(ctx context.Context, projectID, statusID string) error {
	_, err := p.q.ExecContext(ctx, `DELETE FROM issue_claim WHERE org_id = ?1 AND issue_id IN (
		SELECT issue_id FROM issue WHERE org_id = ?1 AND project_id = ?2 AND status_id = ?3)`, p.orgID, projectID, statusID)
	return err
}

func (p issuesSQL) DeleteCatalog(ctx context.Context, kind, id string) error {
	table, col := catalogTable(kind)
	if kind == issues.CatalogLabel {
		// Every issue carrying the label loses it (FR-45).
		if _, err := p.q.ExecContext(ctx, `DELETE FROM issue_label WHERE org_id = ? AND label_id = ?`, p.orgID, id); err != nil {
			return err
		}
	}
	_, err := p.q.ExecContext(ctx, `DELETE FROM `+table+` WHERE org_id = ? AND `+col+` = ?`, p.orgID, id)
	return err
}

func scanStatus(row scanner) (issues.Status, error) {
	var s issues.Status
	err := row.Scan(&s.ID, &s.ProjectID, &s.Name, &s.Category, &s.Rank, &s.WaitsForPerson)
	return s, err
}

func readStatuses(ctx context.Context, q Querier, orgID, projectID string) ([]issues.Status, error) {
	return queryList(ctx, q, scanStatus,
		`SELECT status_id, project_id, name, category, rank, waits_for_person FROM status
		  WHERE org_id = ? AND project_id = ? ORDER BY rank, status_id`, orgID, projectID)
}

func scanType(row scanner) (issues.IssueType, error) {
	var t issues.IssueType
	err := row.Scan(&t.ID, &t.ProjectID, &t.Name, &t.Rank)
	return t, err
}

func readTypes(ctx context.Context, q Querier, orgID, projectID string) ([]issues.IssueType, error) {
	return queryList(ctx, q, scanType,
		`SELECT type_id, project_id, name, rank FROM issue_type
		  WHERE org_id = ? AND project_id = ? ORDER BY rank, type_id`, orgID, projectID)
}

func (p issuesSQL) Statuses(ctx context.Context, projectID string) ([]issues.Status, error) {
	return readStatuses(ctx, p.q, p.orgID, projectID)
}

func (p issuesSQL) Types(ctx context.Context, projectID string) ([]issues.IssueType, error) {
	return readTypes(ctx, p.q, p.orgID, projectID)
}

func (s IssuesStore) Statuses(ctx context.Context, orgID, projectID string) (out []issues.Status, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		out, err = readStatuses(ctx, q, orgID, projectID)
		return err
	})
	return out, err
}

func (s IssuesStore) Types(ctx context.Context, orgID, projectID string) (out []issues.IssueType, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		out, err = readTypes(ctx, q, orgID, projectID)
		return err
	})
	return out, err
}
