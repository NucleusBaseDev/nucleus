package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// What changed since a time (history.ChangedItems), and since when an issue
// is in its status.

func scanChange(row scanner) (history.Change, error) {
	var (
		c                history.Change
		affected, fields string
		at               string
		changes          sql.NullString
	)
	if err := row.Scan(&c.ID, &c.CommandID, &c.Item.Kind, &c.Item.ID, &affected, &at, &c.ActorID, &c.ActorLabel, &c.ActorKind,
		&c.Client, &c.Command, &c.Action, &fields, &changes); err != nil {
		return c, err
	}
	var err error
	if c.At, err = parseTime(at); err != nil {
		return c, err
	}
	if err := json.Unmarshal([]byte(affected), &c.Affected); err != nil {
		return c, err
	}
	if c.Changes, err = scanChanges(changes); err != nil {
		return c, err
	}
	err = json.Unmarshal([]byte(fields), &c.ChangedFields)
	return c, err
}

func (s HistoryStore) ChangesSince(ctx context.Context, orgID, workspaceID string, since time.Time, userID string, limit int) ([]history.Change, error) {
	var out []history.Change
	err := s.readOrg(ctx, orgID, func(q Querier) (err error) {
		out, err = queryRows(ctx, q, scanChange, `
			SELECT activity_id, command_id, item_kind, item_id, affected, updated_at, actor_id, actor_label, actor_kind,
			       client, command, action, changed_fields, changes
			  FROM activity
			 WHERE org_id = ? AND workspace_id = ? AND updated_at > ? AND NOT (actor_kind = 'user' AND actor_id = ?)
			 ORDER BY updated_at DESC, activity_id DESC LIMIT ?`, orgID, workspaceID, fmtTime(since), userID, limit)
		return err
	})
	return out, err
}

func (s HistoryStore) LiveItems(ctx context.Context, orgID string, items []pipeline.ItemRef) (map[pipeline.ItemRef]history.LiveItem, error) {
	ids := map[string][]string{}
	for _, it := range items {
		ids[it.Kind] = append(ids[it.Kind], it.ID)
	}
	out := map[pipeline.ItemRef]history.LiveItem{}
	add := func(row scanner) error {
		var it, in pipeline.ItemRef
		var name, workspaceID string
		if err := row.Scan(&it.Kind, &it.ID, &name, &in.Kind, &in.ID, &workspaceID); err != nil {
			return err
		}
		out[it] = history.LiveItem{Name: name, Container: in, WorkspaceID: workspaceID}
		return nil
	}
	err := s.readOrg(ctx, orgID, func(q Querier) error {
		return eachRow(ctx, q, add, `
			SELECT 'page', p.page_id, p.name, 'kb', k.kb_id, p.workspace_id
			  FROM json_each(?2) x CROSS JOIN page p ON p.page_id = x.value
			  JOIN workspace w ON w.workspace_id = p.workspace_id AND w.trash_unit_id IS NULL AND w.kb_enabled = 1
			  JOIN kb k ON k.workspace_id = p.workspace_id
			 WHERE p.org_id = ?1 AND p.trash_unit_id IS NULL
			UNION ALL
			SELECT 'issue', i.issue_id, i.title, 'project', i.project_id, p.workspace_id
			  FROM json_each(?3) x CROSS JOIN issue i ON i.issue_id = x.value
			  JOIN project p ON p.project_id = i.project_id AND p.trash_unit_id IS NULL `+liveProjectJoin+`
			 WHERE i.org_id = ?1 AND i.trash_unit_id IS NULL
			UNION ALL
			SELECT 'folder', f.folder_id, f.name, 'kb', f.kb_id, k.workspace_id
			  FROM json_each(?4) x CROSS JOIN folder f ON f.folder_id = x.value
			  JOIN kb k ON k.kb_id = f.kb_id
			  JOIN workspace w ON w.workspace_id = k.workspace_id AND w.trash_unit_id IS NULL AND w.kb_enabled = 1
			 WHERE f.org_id = ?1 AND f.trash_unit_id IS NULL
			UNION ALL
			SELECT 'project', p.project_id, p.name, 'project', p.project_id, p.workspace_id
			  FROM json_each(?5) x CROSS JOIN project p ON p.project_id = x.value `+liveProjectJoin+`
			 WHERE p.org_id = ?1 AND p.trash_unit_id IS NULL`,
			orgID, jsonList(ids[history.ItemPage]), jsonList(ids[history.ItemIssue]), jsonList(ids[history.ItemFolder]),
			jsonList(ids[history.ItemProject]))
	})
	return out, err
}

// changedStatus is an activity a that changed an issue's status. A restore
// counts too when it put the status back, which its values tell.
const changedStatus = `(a.command = 'issues.SetStatus'
	OR a.command = 'history.RestoreVersion' AND EXISTS (
	    SELECT 1 FROM json_each(a.changes) c WHERE c.value ->> '$.field' = 'status'))`

func (s HistoryStore) StatusSince(ctx context.Context, orgID, projectID string, issueIDs []string) (map[string]time.Time, error) {
	out := map[string]time.Time{}
	err := s.readOrg(ctx, orgID, func(q Querier) error {
		return eachRow(ctx, q, func(row scanner) error {
			var id, at string
			if err := row.Scan(&id, &at); err != nil {
				return err
			}
			var err error
			out[id], err = parseTime(at)
			return err
		}, `SELECT a.item_id, max(a.created_at) FROM json_each(?3) x CROSS JOIN activity a ON a.item_id = x.value
		     WHERE a.org_id = ?1 AND a.project_id = ?2 AND `+changedStatus+`
		     GROUP BY a.item_id`, orgID, projectID, jsonList(issueIDs))
	})
	return out, err
}

func (s HistoryStore) IntoStatus(ctx context.Context, orgID, projectID, issueID string) (*history.Change, error) {
	var out *history.Change
	err := s.readOrg(ctx, orgID, func(q Querier) error {
		return eachRow(ctx, q, func(row scanner) error {
			c, err := scanChange(row)
			out = &c
			return err
		}, `SELECT a.activity_id, a.command_id, a.item_kind, a.item_id, a.affected, a.created_at, a.actor_id, a.actor_label, a.actor_kind,
			       a.client, a.command, a.action, a.changed_fields, a.changes
			  FROM activity a
			 WHERE a.org_id = ? AND a.project_id = ? AND a.item_id = ? AND (a.action = 'create' OR `+changedStatus+`)
			 ORDER BY a.created_at DESC, a.activity_id DESC LIMIT 1`, orgID, projectID, issueID)
	})
	return out, err
}
