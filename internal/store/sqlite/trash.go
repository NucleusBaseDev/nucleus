package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Container trash (FR-20, FR-21, AD-28): restore, permanent delete
// and the list of trashed projects and workspaces.

var _ history.TrashPort = historySQL{}

// containerTable is the table and id column of a container kind.
func containerTable(kind string) (table, col string, ok bool) {
	switch kind {
	case history.ItemProject:
		return "project", "project_id", true
	case history.ItemWorkspace:
		return "workspace", "workspace_id", true
	}
	return "", "", false
}

func (p historySQL) TrashedUnit(ctx context.Context, kind, id string) (history.TrashUnit, bool, error) {
	table, col, ok := containerTable(kind)
	if !ok {
		return history.TrashUnit{}, false, nil
	}
	var u history.TrashUnit
	var parent sql.NullString
	var at string
	err := p.q.QueryRowContext(ctx, `
		SELECT u.trash_unit_id, u.root_kind, u.root_id, u.original_parent_id, u.trashed_by, u.actor_label, u.client, u.created_at
		  FROM trash_unit u JOIN `+table+` x ON x.trash_unit_id = u.trash_unit_id
		 WHERE u.org_id = ? AND u.root_kind = ? AND u.root_id = ? AND x.`+col+` = ?`,
		p.orgID, kind, id, id).Scan(&u.ID, &u.RootKind, &u.RootID, &parent, &u.TrashedBy, &u.ActorLabel, &u.Client, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return u, false, nil
	}
	if err != nil {
		return u, false, err
	}
	u.OriginalParentID = parent.String
	u.CreatedAt, err = parseTime(at)
	return u, err == nil, err
}

func (p historySQL) ContainerName(ctx context.Context, kind, id string) (string, bool, error) {
	table, col, ok := containerTable(kind)
	if !ok {
		return "", false, nil
	}
	var name string
	err := p.q.QueryRowContext(ctx, `SELECT name FROM `+table+` WHERE org_id = ? AND `+col+` = ?`, p.orgID, id).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return name, err == nil, err
}

func (p historySQL) WorkspaceLive(ctx context.Context, id string) (bool, error) {
	return workspaceLive(ctx, p.q, p.orgID, id)
}

func (p historySQL) LiveWorkspaceNamed(ctx context.Context, name, exceptID string) (bool, error) {
	var n int
	err := p.q.QueryRowContext(ctx, `
		SELECT count(*) FROM workspace
		 WHERE org_id = ? AND workspace_id <> ? AND trash_unit_id IS NULL AND lower(name) = lower(?)`,
		p.orgID, exceptID, name).Scan(&n)
	return n > 0, err
}

func (p historySQL) ClearTrashUnit(ctx context.Context, unitID string) error {
	for _, table := range []string{"page", "folder", "issue", "project", "workspace", "comment"} {
		if _, err := p.q.ExecContext(ctx, `UPDATE `+table+` SET trash_unit_id = NULL WHERE org_id = ? AND trash_unit_id = ?`,
			p.orgID, unitID); err != nil {
			return err
		}
	}
	_, err := p.q.ExecContext(ctx, `DELETE FROM trash_unit WHERE org_id = ? AND trash_unit_id = ?`, p.orgID, unitID)
	return err
}

// projectPurge deletes everything a project holds, then the project. The
// items are named by a subquery on issue, so it runs before issue's delete.
var projectPurge = []string{
	`DELETE FROM link WHERE org_id = ?1 AND (source_id IN (SELECT issue_id FROM issue WHERE project_id = ?2)
	   OR target_id IN (SELECT issue_id FROM issue WHERE project_id = ?2))`,
	`DELETE FROM linked_page_group WHERE org_id = ?1 AND issue_id IN (SELECT issue_id FROM issue WHERE project_id = ?2)`,
	`DELETE FROM version WHERE org_id = ?1 AND item_id IN (SELECT issue_id FROM issue WHERE project_id = ?2)`,
	`DELETE FROM version_item WHERE org_id = ?1 AND item_id IN (SELECT issue_id FROM issue WHERE project_id = ?2)`,
	`DELETE FROM trash_unit WHERE org_id = ?1 AND (root_id = ?2 OR root_id IN (SELECT issue_id FROM issue WHERE project_id = ?2)
	   OR root_id IN (SELECT comment_id FROM comment WHERE issue_id IN (SELECT issue_id FROM issue WHERE project_id = ?2)))`,
	`DELETE FROM activity WHERE org_id = ?1 AND (project_id = ?2 OR item_id = ?2
	   OR item_id IN (SELECT issue_id FROM issue WHERE project_id = ?2))`,
	`DELETE FROM setting WHERE org_id = ?1 AND level = 'project' AND scope_id = ?2`,
	`DELETE FROM issue_label WHERE org_id = ?1 AND issue_id IN (SELECT issue_id FROM issue WHERE project_id = ?2)`,
	`DELETE FROM issue_claim WHERE org_id = ?1 AND issue_id IN (SELECT issue_id FROM issue WHERE project_id = ?2)`,
	`DELETE FROM choices_done WHERE org_id = ?1 AND item_kind = 'issue' AND item_id IN (SELECT issue_id FROM issue WHERE project_id = ?2)`,
	`DELETE FROM comment WHERE org_id = ?1 AND issue_id IN (SELECT issue_id FROM issue WHERE project_id = ?2)`,
	`DELETE FROM issue_attr WHERE org_id = ?1 AND issue_id IN (SELECT issue_id FROM issue WHERE project_id = ?2)`,
	`DELETE FROM search_block WHERE org_id = ?1 AND item_kind = 'issue' AND item_id IN (SELECT issue_id FROM issue WHERE project_id = ?2)`,
	`DELETE FROM issue WHERE org_id = ?1 AND project_id = ?2`,
	`DELETE FROM label WHERE org_id = ?1 AND project_id = ?2`,
	`DELETE FROM status WHERE org_id = ?1 AND project_id = ?2`,
	`DELETE FROM issue_type WHERE org_id = ?1 AND project_id = ?2`,
	`DELETE FROM project WHERE org_id = ?1 AND project_id = ?2`,
}

// workspacePurge deletes a workspace's KB and everything in it, then the
// workspace; its projects are purged first. Folders and pages are found
// through the workspace's KB.
var workspacePurge = []string{
	`DELETE FROM link WHERE org_id = ?1 AND (source_id IN (SELECT page_id FROM page WHERE workspace_id = ?2)
	   OR target_id IN (SELECT page_id FROM page WHERE workspace_id = ?2))`,
	`DELETE FROM linked_page_group WHERE org_id = ?1 AND page_id IN (SELECT page_id FROM page WHERE workspace_id = ?2)`,
	`DELETE FROM version WHERE org_id = ?1 AND item_id IN (SELECT page_id FROM page WHERE workspace_id = ?2)`,
	`DELETE FROM version_item WHERE org_id = ?1 AND item_id IN (SELECT page_id FROM page WHERE workspace_id = ?2)`,
	`DELETE FROM trash_unit WHERE org_id = ?1 AND (root_id = ?2
	   OR root_id IN (SELECT page_id FROM page WHERE workspace_id = ?2)
	   OR root_id IN (SELECT f.folder_id FROM folder f JOIN kb k ON k.kb_id = f.kb_id WHERE k.workspace_id = ?2))`,
	`DELETE FROM activity WHERE org_id = ?1 AND (workspace_id = ?2 OR item_id = ?2)`,
	`DELETE FROM setting WHERE org_id = ?1 AND level = 'workspace' AND scope_id = ?2`,
	`DELETE FROM issue_attr WHERE org_id = ?1 AND attr_id IN
	   (SELECT attr_id FROM attribute_def WHERE level = 'workspace' AND scope_id = ?2)`,
	`DELETE FROM attribute_def WHERE org_id = ?1 AND level = 'workspace' AND scope_id = ?2`,
	`DELETE FROM search_block WHERE org_id = ?1 AND item_kind = 'page' AND item_id IN (SELECT page_id FROM page WHERE workspace_id = ?2)`,
	`DELETE FROM choices_done WHERE org_id = ?1 AND item_kind = 'page' AND item_id IN (SELECT page_id FROM page WHERE workspace_id = ?2)`,
	`DELETE FROM page WHERE org_id = ?1 AND workspace_id = ?2`,
	`DELETE FROM folder WHERE org_id = ?1 AND kb_id IN (SELECT kb_id FROM kb WHERE workspace_id = ?2)`,
	`DELETE FROM kb WHERE org_id = ?1 AND workspace_id = ?2`,
	`DELETE FROM today_visit WHERE org_id = ?1 AND workspace_id = ?2`,
	`DELETE FROM workspace WHERE org_id = ?1 AND workspace_id = ?2`,
}

func (p historySQL) PurgeContainer(ctx context.Context, kind, id string) ([]pipeline.ItemRef, error) {
	var projects []string
	switch kind {
	case history.ItemProject:
		projects = []string{id}
	case history.ItemWorkspace:
		var err error
		projects, err = queryRows(ctx, p.q, scanText, `SELECT project_id FROM project WHERE org_id = ? AND workspace_id = ? ORDER BY project_id`,
			p.orgID, id)
		if err != nil {
			return nil, err
		}
	default:
		return nil, pipeline.Errorf(pipeline.CodeValidation, "%s is not a container", kind)
	}
	var deleted []pipeline.ItemRef
	for _, pid := range projects {
		if err := p.execAll(ctx, projectPurge, pid); err != nil {
			return nil, err
		}
		deleted = append(deleted, pipeline.ItemRef{Kind: history.ItemProject, ID: pid})
	}
	if kind == history.ItemWorkspace {
		// The KB may hold grants of its own: report it too.
		var kbID string
		err := p.q.QueryRowContext(ctx, `SELECT kb_id FROM kb WHERE org_id = ? AND workspace_id = ?`, p.orgID, id).Scan(&kbID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err := p.execAll(ctx, workspacePurge, id); err != nil {
			return nil, err
		}
		if kbID != "" {
			deleted = append(deleted, pipeline.ItemRef{Kind: "kb", ID: kbID})
		}
		deleted = append(deleted, pipeline.ItemRef{Kind: history.ItemWorkspace, ID: id})
	}
	return deleted, nil
}

func (p historySQL) execAll(ctx context.Context, stmts []string, id string) error {
	for _, q := range stmts {
		if _, err := p.q.ExecContext(ctx, q, p.orgID, id); err != nil {
			return err
		}
	}
	return nil
}

func scanTrashedContainer(row scanner) (history.TrashedContainer, error) {
	var t history.TrashedContainer
	var at string
	var order int64
	if err := row.Scan(&t.ItemKind, &t.ItemID, &t.Name, &t.KeyPrefix, &t.WorkspaceID, &t.Issues, &t.Pages, &t.Projects,
		&t.TrashedBy, &t.ActorLabel, &at, &order); err != nil {
		return t, err
	}
	var err error
	t.TrashedAt, err = parseTime(at)
	return t, err
}

func (s HistoryStore) TrashedContainers(ctx context.Context, orgID string) ([]history.TrashedContainer, error) {
	var out []history.TrashedContainer
	err := s.readOrg(ctx, orgID, func(q Querier) (err error) {
		// Units trashed within one clock tick share created_at; rowid is the
		// order they were trashed in.
		out, err = queryRows(ctx, q, scanTrashedContainer, `
			SELECT 'project', p.project_id, p.name, p.key_prefix, p.workspace_id,
			       (SELECT count(*) FROM issue i WHERE i.project_id = p.project_id), 0, 0,
			       u.trashed_by, u.actor_label, u.created_at, u.rowid
			  FROM trash_unit u
			  JOIN project p ON p.trash_unit_id = u.trash_unit_id AND p.project_id = u.root_id
			  JOIN workspace w ON w.workspace_id = p.workspace_id AND w.trash_unit_id IS NULL
			 WHERE u.org_id = ?1 AND u.root_kind = 'project'
			UNION ALL
			SELECT 'workspace', w.workspace_id, w.name, '', w.workspace_id,
			       (SELECT count(*) FROM issue i JOIN project p ON p.project_id = i.project_id WHERE p.workspace_id = w.workspace_id),
			       (SELECT count(*) FROM page g WHERE g.workspace_id = w.workspace_id),
			       (SELECT count(*) FROM project p WHERE p.workspace_id = w.workspace_id),
			       u.trashed_by, u.actor_label, u.created_at, u.rowid
			  FROM trash_unit u
			  JOIN workspace w ON w.trash_unit_id = u.trash_unit_id AND w.workspace_id = u.root_id
			 WHERE u.org_id = ?1 AND u.root_kind = 'workspace'
			 ORDER BY 11 DESC, 12 DESC`, orgID)
		return err
	})
	return out, err
}

// TrashFiles is the step after a trash command commits (AD-28): an
// organization's file moves to or from data/trash/orgs/, or is deleted;
// a permanently deleted container's grants and theme assets go from instance.db. A failure
// is logged: the command has happened, and ReconcileTrash finishes a file
// step at the next start.
type TrashFiles struct {
	m   *Manager
	log *slog.Logger
}

// NewTrashFiles returns the trash committer over m.
func NewTrashFiles(m *Manager, log *slog.Logger) TrashFiles { return TrashFiles{m: m, log: log} }

func (t TrashFiles) Committed(ctx context.Context, c *pipeline.Call) {
	var err error
	switch cmd := c.Command.(type) {
	case interface{ TrashedOrgID() string }:
		err = t.m.TrashOrgFile(ctx, cmd.TrashedOrgID())
	case interface{ RestoredOrgID() string }:
		err = t.m.RestoreOrgFile(ctx, cmd.RestoredOrgID())
	case interface{ PurgedOrgID() string }:
		// Its file may still wait to be moved to the trash.
		err = errors.Join(t.m.TrashOrgFile(ctx, cmd.PurgedOrgID()), t.m.PurgeOrgFile(cmd.PurgedOrgID()))
	case interface{ PurgedContainers() []pipeline.ItemRef }:
		err = t.deleteContainerData(ctx, c.Command.Target().OrgID, cmd.PurgedContainers())
	default:
		return
	}
	if err != nil && t.log != nil {
		t.log.Error("trash step after commit failed", slog.String("command", c.Name), slog.Any("error", err))
	}
}

func (t TrashFiles) deleteContainerData(ctx context.Context, orgID string, refs []pipeline.ItemRef) error {
	if len(refs) == 0 {
		return nil
	}
	t2, err := t.m.Begin(ctx, pipeline.InstanceFile())
	if err != nil {
		return err
	}
	defer t2.Rollback()
	q := t2.(*tx).sql
	for _, r := range refs {
		if _, err := q.ExecContext(ctx, `DELETE FROM grants WHERE org_id = ? AND resource_kind = ? AND resource_id = ?`,
			orgID, r.Kind, r.ID); err != nil {
			return err
		}
		switch r.Kind {
		case history.ItemProject:
			_, err = q.ExecContext(ctx, `DELETE FROM theme_asset WHERE org_id = ? AND project_id = ?`, orgID, r.ID)
		case history.ItemWorkspace:
			_, err = q.ExecContext(ctx, `DELETE FROM theme_asset WHERE org_id = ? AND workspace_id = ?`, orgID, r.ID)
		}
		if err != nil {
			return err
		}
	}
	return t2.Commit()
}
