package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Activity rows and trash units (AD-32, AD-28): the history port's writes,
// and the workspace and item feeds.

func (p historySQL) Describe(ctx context.Context, kind, id string) (history.ItemInfo, bool, error) {
	var (
		q      string
		info   history.ItemInfo
		parent sql.NullString
	)
	switch kind {
	case history.ItemPage:
		q = `SELECT name, workspace_id, '', folder_id FROM page WHERE org_id = ? AND page_id = ?`
	case history.ItemFolder:
		q = `SELECT name, workspace_id, '', parent_id FROM folder WHERE org_id = ? AND folder_id = ?`
	case history.ItemIssue:
		q = `SELECT i.title, p.workspace_id, i.project_id, NULL FROM issue i JOIN project p ON p.project_id = i.project_id
		      WHERE i.org_id = ? AND i.issue_id = ?`
	case history.ItemProject:
		q = `SELECT name, workspace_id, project_id, NULL FROM project WHERE org_id = ? AND project_id = ?`
	default:
		return info, false, nil
	}
	err := p.q.QueryRowContext(ctx, q, p.orgID, id).Scan(&info.Name, &info.WorkspaceID, &info.ProjectID, &parent)
	if errors.Is(err, sql.ErrNoRows) {
		return info, false, nil
	}
	info.FolderID = parent.String
	return info, err == nil, err
}

func (p historySQL) OpenEntry(ctx context.Context, kind, id, tabID, actorID, command string, since time.Time) (history.Entry, bool, error) {
	var e history.Entry
	var fields string
	var changes sql.NullString
	err := p.q.QueryRowContext(ctx, `
		SELECT activity_id, changed_fields, changes FROM activity
		 WHERE org_id = ? AND item_kind = ? AND item_id = ? AND tab_id = ? AND actor_id = ? AND command = ?
		   AND updated_at >= ?
		 ORDER BY updated_at DESC LIMIT 1`, p.orgID, kind, id, tabID, actorID, command, fmtTime(since)).Scan(&e.ID, &fields, &changes)
	if errors.Is(err, sql.ErrNoRows) {
		return e, false, nil
	}
	if err != nil {
		return e, false, err
	}
	if err := json.Unmarshal([]byte(fields), &e.ChangedFields); err != nil {
		return e, false, err
	}
	e.Changes, err = scanChanges(changes)
	return e, err == nil, err
}

// changesColumn writes an entry's recorded values: NULL without any.
func changesColumn(changes []pipeline.FieldChange) (any, error) {
	if len(changes) == 0 {
		return nil, nil
	}
	b, err := json.Marshal(changes)
	return string(b), err
}

func (p historySQL) InsertEntry(ctx context.Context, e history.Entry) error {
	fields, err := json.Marshal(e.ChangedFields)
	if err != nil {
		return err
	}
	affected, err := json.Marshal(e.Affected)
	if err != nil {
		return err
	}
	changes, err := changesColumn(e.Changes)
	if err != nil {
		return err
	}
	_, err = p.q.ExecContext(ctx, `
		INSERT INTO activity (org_id, activity_id, command_id, command, workspace_id, actor_id, actor_label, actor_kind,
		                      client, action, item_kind, item_id, item_name, project_id, folder_id, changed_fields, changes,
		                      version_id, affected, tab_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.orgID, e.ID, e.CommandID, e.Command, e.WorkspaceID, e.ActorID, e.ActorLabel, e.ActorKind,
		e.Client, e.Action, e.ItemKind, e.ItemID, e.ItemName, nullable(e.ProjectID), nullable(e.FolderID), string(fields), changes,
		nullable(e.VersionID), string(affected), e.TabID, fmtTime(e.CreatedAt), fmtTime(e.UpdatedAt))
	return err
}

func (p historySQL) TouchEntry(ctx context.Context, e history.Entry) error {
	fields, err := json.Marshal(e.ChangedFields)
	if err != nil {
		return err
	}
	changes, err := changesColumn(e.Changes)
	if err != nil {
		return err
	}
	_, err = p.q.ExecContext(ctx, `
		UPDATE activity SET updated_at = ?, changed_fields = ?, changes = ?, version_id = COALESCE(?, version_id)
		 WHERE org_id = ? AND activity_id = ?`, fmtTime(e.UpdatedAt), string(fields), changes, nullable(e.VersionID), p.orgID, e.ID)
	return err
}

func (p historySQL) InsertTrashUnit(ctx context.Context, u history.TrashUnit) error {
	_, err := p.q.ExecContext(ctx, `
		INSERT INTO trash_unit (org_id, trash_unit_id, root_kind, root_id, original_parent_id, trashed_by, actor_label,
		                        client, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.orgID, u.ID, u.RootKind, u.RootID, nullable(u.OriginalParentID), u.TrashedBy, u.ActorLabel, u.Client,
		fmtTime(u.CreatedAt))
	return err
}

// scanChanges reads a row's recorded values: none when NULL.
func scanChanges(s sql.NullString) (out []pipeline.FieldChange, err error) {
	if s.Valid {
		err = json.Unmarshal([]byte(s.String), &out)
	}
	return out, err
}

func scanStoredEntry(row scanner) (history.StoredEntry, error) {
	var (
		e                history.StoredEntry
		fields, affected string
		created, updated string
		changes          sql.NullString
	)
	if err := row.Scan(&e.ID, &e.CommandID, &e.Command, &e.WorkspaceID, &e.ActorID, &e.ActorLabel, &e.ActorKind,
		&e.Client, &e.Action, &e.ItemKind, &e.ItemID, &e.ItemName, &e.ProjectID, &e.FolderID, &fields, &changes,
		&e.VersionID, &affected, &e.TabID, &created, &updated, &e.ItemKey, &e.ItemLive, &e.RevertVersionID, &e.VersionExpired); err != nil {
		return e, err
	}
	if err := json.Unmarshal([]byte(fields), &e.ChangedFields); err != nil {
		return e, err
	}
	if err := json.Unmarshal([]byte(affected), &e.Affected); err != nil {
		return e, err
	}
	var err error
	if e.Changes, err = scanChanges(changes); err != nil {
		return e, err
	}
	if e.CreatedAt, err = parseTime(created); err != nil {
		return e, err
	}
	e.UpdatedAt, err = parseTime(updated)
	return e, err
}

// Activity is the feed query. Item liveness and issue keys are read now, and
// so is the revert target: the item's version just before the one the entry
// recorded (the state the command changed). The entry is expired when either
// was pruned.
func (s HistoryStore) Activity(ctx context.Context, orgID, workspaceID string, f history.ActivityFilter, after *history.ActivityCursor, limit int) ([]history.StoredEntry, error) {
	var (
		where = []string{`a.org_id = ?`, `a.workspace_id = ?`}
		args  = []any{orgID, workspaceID}
		with  string
	)
	add := func(cond string, v ...any) {
		where = append(where, cond)
		args = append(args, v...)
	}
	if f.ActorID != "" {
		add(`a.actor_id = ?`, f.ActorID)
	}
	if f.ActorKind != "" {
		add(`a.actor_kind = ?`, f.ActorKind)
	}
	if f.Client != "" {
		add(`a.client = ?`, f.Client)
	}
	if f.Action != "" {
		add(`a.action = ?`, f.Action)
	}
	if f.ItemKind != "" {
		add(`a.item_kind = ?`, f.ItemKind)
	}
	if f.ProjectID != "" {
		add(`a.project_id = ?`, f.ProjectID)
	}
	var withArgs []any
	if f.FolderID != "" {
		// The folder and everything inside it, trashed rows included.
		with = `WITH RECURSIVE sub(id) AS (
		          SELECT folder_id FROM folder WHERE org_id = ? AND folder_id = ?
		          UNION SELECT f.folder_id FROM folder f JOIN sub ON f.parent_id = sub.id WHERE f.org_id = ?) `
		withArgs = []any{orgID, f.FolderID, orgID}
		where = append(where, `(a.folder_id IN (SELECT id FROM sub) OR (a.item_kind = 'folder' AND a.item_id IN (SELECT id FROM sub)))`)
	}
	if !f.Since.IsZero() {
		add(`a.updated_at >= ?`, fmtTime(f.Since))
	}
	if !f.Until.IsZero() {
		add(`a.updated_at < ?`, fmtTime(f.Until))
	}
	if after != nil {
		add(`(a.updated_at < ? OR (a.updated_at = ? AND a.activity_id < ?))`,
			fmtTime(after.UpdatedAt), fmtTime(after.UpdatedAt), after.ID)
	}
	query := with + `
		SELECT a.activity_id, a.command_id, a.command, a.workspace_id, a.actor_id, a.actor_label, a.actor_kind, a.client,
		       a.action, a.item_kind, a.item_id, a.item_name, COALESCE(a.project_id, ''), COALESCE(a.folder_id, ''),
		       a.changed_fields, a.changes, COALESCE(a.version_id, ''), a.affected, a.tab_id, a.created_at, a.updated_at,
		       COALESCE((SELECT r.key_prefix || '-' || i.number FROM issue i JOIN project r ON r.project_id = i.project_id
		                  WHERE a.item_kind = 'issue' AND i.issue_id = a.item_id),
		                (SELECT r.key_prefix FROM project r WHERE a.item_kind = 'project' AND r.project_id = a.item_id), ''),
		       CASE a.item_kind
		         WHEN 'project' THEN EXISTS (SELECT 1 FROM project x WHERE x.project_id = a.item_id AND x.trash_unit_id IS NULL)
		         WHEN 'page' THEN EXISTS (SELECT 1 FROM page x WHERE x.page_id = a.item_id AND x.trash_unit_id IS NULL)
		         WHEN 'folder' THEN EXISTS (SELECT 1 FROM folder x WHERE x.folder_id = a.item_id AND x.trash_unit_id IS NULL)
		         ELSE EXISTS (SELECT 1 FROM issue x JOIN project r ON r.project_id = x.project_id
		                       WHERE x.issue_id = a.item_id AND x.trash_unit_id IS NULL AND r.trash_unit_id IS NULL)
		       END,
		       COALESCE((SELECT p.version_id FROM version v JOIN version p
		                  ON p.item_kind = v.item_kind AND p.item_id = v.item_id AND p.number = v.number - 1
		                 WHERE v.version_id = a.version_id), ''),
		       a.version_id IS NOT NULL AND NOT EXISTS (
		         SELECT 1 FROM version v WHERE v.version_id = a.version_id
		            AND (v.number = 1 OR EXISTS (SELECT 1 FROM version p
		                  WHERE p.item_kind = v.item_kind AND p.item_id = v.item_id AND p.number = v.number - 1)))
		  FROM activity a
		 WHERE ` + strings.Join(where, ` AND `) + `
		 ORDER BY a.updated_at DESC, a.activity_id DESC
		 LIMIT ?`
	args = append(append(withArgs, args...), limit)
	var out []history.StoredEntry
	err := s.readOrg(ctx, orgID, func(q Querier) (err error) {
		out, err = queryRows(ctx, q, scanStoredEntry, query, args...)
		return err
	})
	return out, err
}

func (s HistoryStore) WorkspaceLive(ctx context.Context, orgID, workspaceID string) (bool, error) {
	var live bool
	err := s.readOrg(ctx, orgID, func(q Querier) (err error) {
		live, err = workspaceLive(ctx, q, orgID, workspaceID)
		return err
	})
	return live, err
}

func scanItemEvent(row scanner) (history.ItemEvent, error) {
	var e history.ItemEvent
	var at, updated, fields string
	var changes sql.NullString
	if err := row.Scan(&e.ID, &at, &updated, &e.ActorID, &e.ActorLabel, &e.ActorKind, &e.Client, &e.Command, &e.Action, &fields, &changes); err != nil {
		return e, err
	}
	var err error
	if e.At, err = parseTime(at); err != nil {
		return e, err
	}
	if e.UpdatedAt, err = parseTime(updated); err != nil {
		return e, err
	}
	if e.Changes, err = scanChanges(changes); err != nil {
		return e, err
	}
	err = json.Unmarshal([]byte(fields), &e.ChangedFields)
	return e, err
}

func (s HistoryStore) ItemActivity(ctx context.Context, orgID, kind, itemID string, exclude []string, after *history.ItemPosition, newest bool, limit int) ([]history.ItemEvent, error) {
	cmp, dir := ">", "ASC"
	if newest {
		cmp, dir = "<", "DESC"
	}
	where := []string{`org_id = ?`, `item_kind = ?`, `item_id = ?`}
	args := []any{orgID, kind, itemID}
	if len(exclude) > 0 {
		where = append(where, `command NOT IN (`+strings.TrimSuffix(strings.Repeat(`?,`, len(exclude)), `,`)+`)`)
		for _, c := range exclude {
			args = append(args, c)
		}
	}
	if after != nil {
		where = append(where, `(created_at `+cmp+` ? OR (created_at = ? AND activity_id `+cmp+` ?))`)
		args = append(args, fmtTime(after.At), fmtTime(after.At), after.ID)
	}
	args = append(args, limit)
	out := []history.ItemEvent{}
	err := s.readOrg(ctx, orgID, func(q Querier) (err error) {
		out, err = queryList(ctx, q, scanItemEvent, `
			SELECT activity_id, created_at, updated_at, actor_id, actor_label, actor_kind, client, command, action, changed_fields, changes
			  FROM activity WHERE `+strings.Join(where, ` AND `)+`
			 ORDER BY created_at `+dir+`, activity_id `+dir+` LIMIT ?`, args...)
		return err
	})
	return out, err
}
