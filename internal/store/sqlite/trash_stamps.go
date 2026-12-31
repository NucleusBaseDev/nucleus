package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Trash stamps (AD-28): moving an item into a trash unit, and whether an item
// is in one.

func (p kbSQL) StampTrash(ctx context.Context, kind, id, unitID string) ([]pipeline.ItemRef, error) {
	switch kind {
	case kb.KindPage:
		res, err := p.q.ExecContext(ctx, `UPDATE page SET trash_unit_id = ? WHERE org_id = ? AND page_id = ? AND trash_unit_id IS NULL`,
			unitID, p.orgID, id)
		if err != nil {
			return nil, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil, pipeline.Errorf(pipeline.CodeNotFound, "page not found")
		}
		return []pipeline.ItemRef{{Kind: kb.KindPage, ID: id}}, nil
	case kb.KindFolder:
		// Live descendants only: an item already in a unit keeps its own.
		items, err := queryRows(ctx, p.q, func(row scanner) (pipeline.ItemRef, error) {
			var it pipeline.ItemRef
			var depth int
			err := row.Scan(&it.Kind, &it.ID, &depth)
			return it, err
		}, `
			WITH RECURSIVE sub(id, depth) AS (
			  SELECT folder_id, 0 FROM folder WHERE org_id = ? AND folder_id = ? AND trash_unit_id IS NULL
			  UNION ALL
			  SELECT f.folder_id, sub.depth + 1 FROM folder f JOIN sub ON f.parent_id = sub.id
			   WHERE f.org_id = ? AND f.trash_unit_id IS NULL)
			SELECT 'folder', id, depth FROM sub
			UNION ALL
			SELECT 'page', p.page_id, sub.depth + 1 FROM page p JOIN sub ON p.folder_id = sub.id
			 WHERE p.org_id = ? AND p.trash_unit_id IS NULL
			ORDER BY 3, 1, 2`, p.orgID, id, p.orgID, p.orgID)
		if err != nil {
			return nil, err
		}
		if len(items) == 0 {
			return nil, pipeline.Errorf(pipeline.CodeNotFound, "folder not found")
		}
		for _, it := range items {
			table, col := "folder", "folder_id"
			if it.Kind == kb.KindPage {
				table, col = "page", "page_id"
			}
			if _, err := p.q.ExecContext(ctx, `UPDATE `+table+` SET trash_unit_id = ? WHERE org_id = ? AND `+col+` = ?`,
				unitID, p.orgID, it.ID); err != nil {
				return nil, err
			}
		}
		return items, nil
	}
	return nil, fmt.Errorf("sqlite: no kb item kind %q", kind)
}

func (p issuesSQL) StampTrash(ctx context.Context, id, unitID string) error {
	res, err := p.q.ExecContext(ctx, `UPDATE issue SET trash_unit_id = ? WHERE org_id = ? AND issue_id = ? AND trash_unit_id IS NULL`,
		unitID, p.orgID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return pipeline.Errorf(pipeline.CodeNotFound, "issue not found")
	}
	return nil
}

func (p issuesSQL) StampProjectTrash(ctx context.Context, id, unitID string) error {
	res, err := p.q.ExecContext(ctx, `UPDATE project SET trash_unit_id = ? WHERE org_id = ? AND project_id = ? AND trash_unit_id IS NULL`,
		unitID, p.orgID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return pipeline.Errorf(pipeline.CodeNotFound, "project not found")
	}
	return nil
}

func (p orgFileSQL) StampWorkspaceTrash(ctx context.Context, id, unitID string) error {
	res, err := p.q.ExecContext(ctx, `UPDATE workspace SET trash_unit_id = ? WHERE org_id = ? AND workspace_id = ? AND trash_unit_id IS NULL`,
		unitID, p.orgID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return pipeline.Errorf(pipeline.CodeNotFound, "workspace not found")
	}
	return nil
}

func (s KBStore) Trashed(ctx context.Context, orgID, kind, id string) (workspaceID, unitID string, err error) {
	table, col := "page", "page_id"
	if kind == kb.KindFolder {
		table, col = "folder", "folder_id"
	} else if kind != kb.KindPage {
		return "", "", nil
	}
	_, err = s.readOrg(ctx, orgID, func(q Querier) error {
		return noRowOK(q.QueryRowContext(ctx, `SELECT workspace_id, COALESCE(trash_unit_id, '') FROM `+table+` WHERE org_id = ? AND `+col+` = ?`,
			orgID, id).Scan(&workspaceID, &unitID))
	})
	return workspaceID, unitID, err
}

func (s IssuesStore) IssueTrashed(ctx context.Context, orgID, projectID string, number int64) (unitID string, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		return noRowOK(q.QueryRowContext(ctx, `SELECT COALESCE(trash_unit_id, '') FROM issue WHERE org_id = ? AND project_id = ? AND number = ?`,
			orgID, projectID, number).Scan(&unitID))
	})
	return unitID, err
}

// noRowOK drops the error of a row that isn't there: what it would have filled
// stays empty.
func noRowOK(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}
