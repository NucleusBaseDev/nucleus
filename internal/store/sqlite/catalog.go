package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// A project's catalog (BEN-24, BEN-38): statuses, issue types and labels.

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

func readLabels(ctx context.Context, q Querier, orgID, projectID string) ([]issues.Label, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT label_id, project_id, name, color FROM label
		  WHERE org_id = ? AND project_id = ? ORDER BY name COLLATE NOCASE, label_id`, orgID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []issues.Label{}
	for rows.Next() {
		var l issues.Label
		if err := rows.Scan(&l.ID, &l.ProjectID, &l.Name, &l.Color); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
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

func (p issuesSQL) CatalogUseCount(ctx context.Context, kind, id string) (int, error) {
	col := "status_id"
	if kind == issues.CatalogType {
		col = "type_id"
	}
	var n int
	err := p.q.QueryRowContext(ctx, `SELECT count(*) FROM issue WHERE org_id = ? AND `+col+` = ?`, p.orgID, id).Scan(&n)
	return n, err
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
