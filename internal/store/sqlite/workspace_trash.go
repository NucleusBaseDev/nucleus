package sqlite

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

var _ history.WorkspaceTrashPort = historySQL{}

// Only unit roots are actionable. The same joins bind writes to the live
// workspace and project of the requested root, even for old browser tabs.
// Units trashed within one clock tick share created_at; rowid is the order
// they were trashed in.
const workspaceTrashQuery = `
	WITH roots AS (
		SELECT 'page' kind, p.page_id id, p.trash_unit_id unit, p.name, f.name location,
		       f.trash_unit_id IS NOT NULL blocked
		  FROM page p JOIN folder f ON f.folder_id = p.folder_id
		 WHERE p.workspace_id = ?2 AND p.trash_unit_id IS NOT NULL
		UNION ALL
		SELECT 'folder', f.folder_id, f.trash_unit_id, f.name, parent.name, parent.trash_unit_id IS NOT NULL
		  FROM folder f JOIN folder parent ON parent.folder_id = f.parent_id
		 WHERE f.workspace_id = ?2 AND f.trash_unit_id IS NOT NULL
		UNION ALL
		SELECT 'issue', i.issue_id, i.trash_unit_id, p.key_prefix || '-' || i.number || ' ' || i.title,
		       p.name, parent.trash_unit_id IS NOT NULL
		  FROM issue i JOIN project p ON p.project_id = i.project_id
		  LEFT JOIN issue parent ON parent.issue_id = i.parent_id
		 WHERE p.workspace_id = ?2 AND p.trash_unit_id IS NULL AND i.trash_unit_id IS NOT NULL
	)
	SELECT r.unit, r.kind, r.id, r.name, r.location, r.blocked, u.trashed_by, u.actor_label, u.created_at
	  FROM roots r JOIN trash_unit u ON u.trash_unit_id = r.unit AND u.root_id = r.id AND u.root_kind = r.kind
	  JOIN workspace w ON w.workspace_id = ?2 AND w.trash_unit_id IS NULL
	 WHERE u.org_id = ?1 AND (?3 = '' OR r.unit = ?3)
	 ORDER BY u.created_at DESC, u.rowid DESC`

func workspaceTrash(ctx context.Context, q Querier, orgID, wsID, unitID string) ([]history.TrashedItem, error) {
	rows, err := q.QueryContext(ctx, workspaceTrashQuery, orgID, wsID, unitID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []history.TrashedItem
	for rows.Next() {
		var t history.TrashedItem
		var at string
		if err := rows.Scan(&t.UnitID, &t.ItemKind, &t.ItemID, &t.Name, &t.Location, &t.ParentTrashed,
			&t.TrashedBy, &t.ActorLabel, &at); err != nil {
			return nil, err
		}
		if t.TrashedAt, err = parseTime(at); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s HistoryStore) WorkspaceTrash(ctx context.Context, orgID, wsID, unitID string) ([]history.TrashedItem, error) {
	var out []history.TrashedItem
	err := s.readOrg(ctx, orgID, func(q Querier) error {
		var err error
		out, err = workspaceTrash(ctx, q, orgID, wsID, unitID)
		return err
	})
	return out, err
}

func (p historySQL) WorkspaceTrashUnit(ctx context.Context, wsID, unitID string) (history.TrashedItem, bool, error) {
	rows, err := workspaceTrash(ctx, p.q, p.orgID, wsID, unitID)
	if err != nil || len(rows) != 1 {
		return history.TrashedItem{}, false, err
	}
	return rows[0], true, nil
}

// RestoreUnit reports all restored members to the pipeline for revisions,
// activity and cache invalidation. A name conflict rolls the whole unit back.
func (p historySQL) RestoreUnit(ctx context.Context, unitID string) ([]pipeline.ItemRef, error) {
	rows, err := p.q.QueryContext(ctx, `
		SELECT 'folder', folder_id FROM folder WHERE org_id = ?1 AND trash_unit_id = ?2
		UNION ALL SELECT 'page', page_id FROM page WHERE org_id = ?1 AND trash_unit_id = ?2
		UNION ALL SELECT 'issue', issue_id FROM issue WHERE org_id = ?1 AND trash_unit_id = ?2`, p.orgID, unitID)
	if err != nil {
		return nil, err
	}
	var items []pipeline.ItemRef
	for rows.Next() {
		var item pipeline.ItemRef
		if err := rows.Scan(&item.Kind, &item.ID); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, constraintErr(p.ClearTrashUnit(ctx, unitID))
}

// Only rows stamped with this unit are removed. Separately trashed children
// need a surviving parent for their foreign key. Move them to Home while
// still trashed, or detach an issue from its deleted parent. One that was off
// limits to agents through a folder above it gets the Non-AI tag itself: Home
// has none to pass on. Files follow the existing unreferenced-blob cleanup
// policy.
var workspaceItemPurge = []string{
	`UPDATE page SET tag = CASE WHEN ` + underNonAI("page.folder_id") + ` THEN 'non_ai' ELSE tag END,
	      folder_id = (SELECT folder_id FROM folder WHERE workspace_id = page.workspace_id AND is_home = 1)
	  WHERE org_id = ?1 AND trash_unit_id <> ?2 AND folder_id IN (SELECT folder_id FROM folder WHERE trash_unit_id = ?2)`,
	`UPDATE folder SET tag = CASE WHEN ` + underNonAI("folder.parent_id") + ` THEN 'non_ai' ELSE tag END,
	      parent_id = (SELECT h.folder_id FROM folder h WHERE h.kb_id = folder.kb_id AND h.is_home = 1)
	  WHERE org_id = ?1 AND trash_unit_id <> ?2 AND parent_id IN (SELECT folder_id FROM folder WHERE trash_unit_id = ?2)`,
	`UPDATE issue SET parent_id = NULL WHERE org_id = ?1 AND trash_unit_id <> ?2
	  AND parent_id IN (SELECT issue_id FROM issue WHERE trash_unit_id = ?2)`,
	`DELETE FROM link WHERE org_id = ?1 AND (
	    (source_kind = 'page' AND source_id IN (SELECT page_id FROM page WHERE trash_unit_id = ?2))
	    OR (target_kind = 'page' AND target_id IN (SELECT page_id FROM page WHERE trash_unit_id = ?2))
	    OR (source_kind = 'issue' AND source_id IN (SELECT issue_id FROM issue WHERE trash_unit_id = ?2))
	    OR (target_kind = 'issue' AND target_id IN (SELECT issue_id FROM issue WHERE trash_unit_id = ?2)))`,
	`DELETE FROM trash_unit WHERE org_id = ?1 AND root_kind = 'comment' AND root_id IN
	    (SELECT comment_id FROM comment WHERE issue_id IN (SELECT issue_id FROM issue WHERE trash_unit_id = ?2))`,
	`DELETE FROM comment WHERE org_id = ?1 AND issue_id IN (SELECT issue_id FROM issue WHERE trash_unit_id = ?2)`,
	`DELETE FROM issue_attr WHERE org_id = ?1 AND issue_id IN (SELECT issue_id FROM issue WHERE trash_unit_id = ?2)`,
	`DELETE FROM issue_label WHERE org_id = ?1 AND issue_id IN (SELECT issue_id FROM issue WHERE trash_unit_id = ?2)`,
	`DELETE FROM activity WHERE org_id = ?1 AND item_kind = 'folder' AND item_id IN (SELECT folder_id FROM folder WHERE trash_unit_id = ?2)`,
	`DELETE FROM issue WHERE org_id = ?1 AND trash_unit_id = ?2`,
	`DELETE FROM page WHERE org_id = ?1 AND trash_unit_id = ?2`,
	`DELETE FROM folder WHERE org_id = ?1 AND trash_unit_id = ?2`,
	`DELETE FROM trash_unit WHERE org_id = ?1 AND trash_unit_id = ?2`,
}

// underNonAI is true when the folder the column names, or any above it, is
// tagged Non-AI, in the trash or not.
func underNonAI(column string) string {
	return `EXISTS (
	    WITH RECURSIVE up(id) AS (
	        VALUES (` + column + `)
	        UNION
	        SELECT a.parent_id FROM folder a JOIN up ON a.folder_id = up.id WHERE a.org_id = ?1
	    )
	    SELECT 1 FROM folder n JOIN up ON n.folder_id = up.id WHERE n.org_id = ?1 AND n.tag = 'non_ai')`
}

func (p historySQL) PurgeUnit(ctx context.Context, unitID string) error {
	for _, table := range []string{"version", "version_item", "search_block", "activity"} {
		_, err := p.q.ExecContext(ctx, `DELETE FROM `+table+` WHERE org_id = ?1 AND (
			(item_kind = 'page' AND item_id IN (SELECT page_id FROM page WHERE trash_unit_id = ?2))
			OR (item_kind = 'issue' AND item_id IN (SELECT issue_id FROM issue WHERE trash_unit_id = ?2)))`, p.orgID, unitID)
		if err != nil {
			return err
		}
	}
	return p.execAll(ctx, workspaceItemPurge, unitID)
}
