package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	msqlite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Ports of internal/issues: the write port on one org file and the
// read-side Store. Every read skips trashed rows and rows under a trashed
// project or workspace.

func init() {
	RegisterPort(issues.PortIssues, func(q Querier, f pipeline.FileRef, m *Manager) any {
		return issuesSQL{q: q, orgID: f.OrgID, m: m}
	})
}

type issuesSQL struct {
	q     Querier
	orgID string
	// m reads instance.db: project members come from its grants.
	m *Manager
}

var _ issues.Port = issuesSQL{}

// liveProjectJoin restricts p (project) to live rows under a live workspace.
const liveProjectJoin = `JOIN workspace w ON w.workspace_id = p.workspace_id AND w.trash_unit_id IS NULL`

const projectCols = `p.project_id, p.workspace_id, p.name, p.key_prefix, p.next_number, p.revision,
	p.created_by, p.created_at, p.updated_at,
	(SELECT count(*) FROM issue i JOIN status s ON s.status_id = i.status_id
	  WHERE i.project_id = p.project_id AND i.trash_unit_id IS NULL AND s.category <> '` + issues.CategoryDone + `')`

func scanProject(sc interface{ Scan(...any) error }) (issues.Project, error) {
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

// issueCols ends with the issue's label ids, ordered by label name, and its
// custom attribute values (attribute id, name and value) as a JSON array.
const issueCols = `i.issue_id, i.project_id, i.number, p.key_prefix, i.title, i.status_id, i.type_id, i.priority,
	i.revision, i.content_revision, i.created_by, i.created_at, i.updated_at, i.status_changed_at, i.done_at,
	COALESCE(i.assignee_id, ''), COALESCE(i.due_date, ''), COALESCE(i.parent_id, ''), i.rank,
	(SELECT group_concat(il.label_id, ',' ORDER BY l.name COLLATE NOCASE, l.label_id)
	   FROM issue_label il JOIN label l ON l.label_id = il.label_id WHERE il.issue_id = i.issue_id),
	(SELECT json_group_array(json_object('i', ia.attr_id, 'n', d.name, 'v', json(ia.value)))
	   FROM issue_attr ia JOIN attribute_def d ON d.attr_id = ia.attr_id WHERE ia.issue_id = i.issue_id)`

// issueFrom selects live issues of live projects under live workspaces.
const issueFrom = `FROM issue i JOIN project p ON p.project_id = i.project_id AND p.trash_unit_id IS NULL ` + liveProjectJoin

func scanIssue(sc interface{ Scan(...any) error }, extra ...any) (issues.Issue, error) {
	var i issues.Issue
	var prefix, created, updated string
	var changed, done, labels, custom sql.NullString
	dest := append([]any{&i.ID, &i.ProjectID, &i.Number, &prefix, &i.Title, &i.StatusID, &i.TypeID, &i.Priority,
		&i.Revision, &i.ContentRevision, &i.CreatedBy, &created, &updated, &changed, &done,
		&i.AssigneeID, &i.DueDate, &i.ParentID, &i.Rank, &labels, &custom}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return i, err
	}
	if err := scanCustom(&i, custom.String); err != nil {
		return i, err
	}
	i.Key = issues.IssueKey(prefix, i.Number)
	i.LabelIDs = []string{}
	if labels.String != "" {
		i.LabelIDs = strings.Split(labels.String, ",")
	}
	var err error
	if i.CreatedAt, err = parseTime(created); err != nil {
		return i, err
	}
	if i.UpdatedAt, err = parseTime(updated); err != nil {
		return i, err
	}
	if i.StatusChangedAt, err = parseNullTime(changed); err != nil {
		return i, err
	}
	i.DoneAt, err = parseNullTime(done)
	return i, err
}

func parseNullTime(s sql.NullString) (*time.Time, error) {
	if !s.Valid {
		return nil, nil
	}
	t, err := parseTime(s.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func nullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return fmtTime(*t)
}

func (p issuesSQL) WorkspaceLive(ctx context.Context, workspaceID string) (bool, error) {
	return workspaceLive(ctx, p.q, p.orgID, workspaceID)
}

func workspaceLive(ctx context.Context, q Querier, orgID, workspaceID string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx,
		`SELECT count(*) FROM workspace WHERE org_id = ? AND workspace_id = ? AND trash_unit_id IS NULL`,
		orgID, workspaceID).Scan(&n)
	return n > 0, err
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

// issuesUnique maps a unique index, named by the columns SQLite reports
// for it, to the AD-18 conflict reason the handlers would have returned.
var issuesUnique = map[string]string{
	"project.org_id, project.key_prefix": "prefix_taken", // project_prefix
	"project.project_id":                 "id_taken",     // primary key
	"issue.issue_id":                     "id_taken",
	"status.status_id":                   "id_taken",
	"issue_type.type_id":                 "id_taken",
}

// issuesConstraintErr maps a unique or primary-key failure (by SQLite's
// extended result code, then the index) to its AD-18 conflict.
func issuesConstraintErr(err error) error {
	var se *msqlite.Error
	if err == nil || !errors.As(err, &se) ||
		(se.Code() != sqlite3.SQLITE_CONSTRAINT_UNIQUE && se.Code() != sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY) {
		return err
	}
	msg := se.Error()
	cols := msg[strings.LastIndex(msg, "constraint failed: ")+len("constraint failed: "):]
	cols, _, _ = strings.Cut(cols, " (")
	reason, ok := issuesUnique[strings.TrimSpace(cols)]
	if !ok {
		return err
	}
	text := "the id names another item"
	if reason == "prefix_taken" {
		text = "the key prefix is already used"
	}
	return pipeline.Errorf(pipeline.CodeConflict, "%s", text).WithDetails(map[string]any{"reason": reason})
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

func readStatuses(ctx context.Context, q Querier, orgID, projectID string) ([]issues.Status, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT status_id, project_id, name, category, rank FROM status
		  WHERE org_id = ? AND project_id = ? ORDER BY rank, status_id`, orgID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []issues.Status{}
	for rows.Next() {
		var s issues.Status
		if err := rows.Scan(&s.ID, &s.ProjectID, &s.Name, &s.Category, &s.Rank); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func readTypes(ctx context.Context, q Querier, orgID, projectID string) ([]issues.IssueType, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT type_id, project_id, name, rank FROM issue_type
		  WHERE org_id = ? AND project_id = ? ORDER BY rank, type_id`, orgID, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []issues.IssueType{}
	for rows.Next() {
		var t issues.IssueType
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.Name, &t.Rank); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (p issuesSQL) Statuses(ctx context.Context, projectID string) ([]issues.Status, error) {
	return readStatuses(ctx, p.q, p.orgID, projectID)
}

func (p issuesSQL) Types(ctx context.Context, projectID string) ([]issues.IssueType, error) {
	return readTypes(ctx, p.q, p.orgID, projectID)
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

func (p issuesSQL) Issue(ctx context.Context, id string) (issues.Issue, bool, error) {
	i, err := scanIssue(p.q.QueryRowContext(ctx,
		`SELECT `+issueCols+` `+issueFrom+` WHERE i.org_id = ? AND i.issue_id = ? AND i.trash_unit_id IS NULL`, p.orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return issues.Issue{}, false, nil
	}
	return i, err == nil, err
}

func (p issuesSQL) IssueIDUsed(ctx context.Context, id string) (bool, error) {
	var n int
	err := p.q.QueryRowContext(ctx, `SELECT count(*) FROM issue WHERE issue_id = ?`, id).Scan(&n)
	return n > 0, err
}

func (p issuesSQL) SoloMode(ctx context.Context) (bool, error) {
	var solo bool
	err := p.q.QueryRowContext(ctx, `SELECT COALESCE(mode = 'solo', 0) FROM org WHERE org_id = ?`, p.orgID).Scan(&solo)
	return solo, err
}

func (p issuesSQL) UserTimeZone(ctx context.Context, userID string) (string, error) {
	return NewSettingsStore(p.m).UserTimeZone(ctx, userID)
}

func (p issuesSQL) InsertIssue(ctx context.Context, i issues.Issue, description json.RawMessage) error {
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO issue (org_id, issue_id, project_id, number, title, description, status_id, type_id, priority,
		                    revision, content_revision, status_changed_at, done_at, created_by, created_at, updated_at, parent_id, assignee_id, due_date, rank)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.orgID, i.ID, i.ProjectID, i.Number, i.Title, string(description), i.StatusID, i.TypeID, i.Priority,
		nullTime(i.StatusChangedAt), nullTime(i.DoneAt), i.CreatedBy, fmtTime(i.CreatedAt), fmtTime(i.UpdatedAt), nullable(i.ParentID), nullable(i.AssigneeID), nullable(i.DueDate), i.Rank)
	return issuesConstraintErr(err)
}

func (p issuesSQL) Description(ctx context.Context, id string) (json.RawMessage, int64, bool, error) {
	var content string
	var rev int64
	err := p.q.QueryRowContext(ctx,
		`SELECT i.description, i.content_revision `+issueFrom+` WHERE i.org_id = ? AND i.issue_id = ? AND i.trash_unit_id IS NULL`,
		p.orgID, id).Scan(&content, &rev)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	return json.RawMessage(content), rev, true, nil
}

func (p issuesSQL) exec(ctx context.Context, query string, args ...any) error {
	res, err := p.q.ExecContext(ctx, query, args...)
	if err != nil {
		return issuesConstraintErr(err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("sqlite: issues update changed %d rows", n)
	}
	return nil
}

func (p issuesSQL) SetTitle(ctx context.Context, id, title string) error {
	return p.exec(ctx, `UPDATE issue SET title = ? WHERE org_id = ? AND issue_id = ?`, title, p.orgID, id)
}

func (p issuesSQL) SetStatus(ctx context.Context, id, statusID string, changedAt, doneAt *time.Time) error {
	return p.exec(ctx, `UPDATE issue SET status_id = ?, status_changed_at = ?, done_at = ? WHERE org_id = ? AND issue_id = ?`,
		statusID, nullTime(changedAt), nullTime(doneAt), p.orgID, id)
}

func (p issuesSQL) SetType(ctx context.Context, id, typeID string) error {
	return p.exec(ctx, `UPDATE issue SET type_id = ? WHERE org_id = ? AND issue_id = ?`, typeID, p.orgID, id)
}

func (p issuesSQL) SetPriority(ctx context.Context, id, priority string) error {
	return p.exec(ctx, `UPDATE issue SET priority = ? WHERE org_id = ? AND issue_id = ?`, priority, p.orgID, id)
}

func (p issuesSQL) SetAssignee(ctx context.Context, id, userID string) error {
	var v any
	if userID != "" {
		v = userID
	}
	return p.exec(ctx, `UPDATE issue SET assignee_id = ? WHERE org_id = ? AND issue_id = ?`, v, p.orgID, id)
}

func (p issuesSQL) SetDueDate(ctx context.Context, id, date string) error {
	var v any
	if date != "" {
		v = date
	}
	return p.exec(ctx, `UPDATE issue SET due_date = ? WHERE org_id = ? AND issue_id = ?`, v, p.orgID, id)
}

func (p issuesSQL) SetLabels(ctx context.Context, id string, add, remove []string) error {
	for _, l := range remove {
		if _, err := p.q.ExecContext(ctx, `DELETE FROM issue_label WHERE org_id = ? AND issue_id = ? AND label_id = ?`,
			p.orgID, id, l); err != nil {
			return err
		}
	}
	for _, l := range add {
		if _, err := p.q.ExecContext(ctx,
			`INSERT INTO issue_label (org_id, issue_id, label_id) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`,
			p.orgID, id, l); err != nil {
			return err
		}
	}
	return nil
}

func (p issuesSQL) SetParent(ctx context.Context, id, parentID string) error {
	return p.exec(ctx, `UPDATE issue SET parent_id = ? WHERE org_id = ? AND issue_id = ?`, nullable(parentID), p.orgID, id)
}

func (p issuesSQL) ParentOf(ctx context.Context, id string) (string, bool, error) {
	var parent sql.NullString
	err := p.q.QueryRowContext(ctx, `SELECT parent_id FROM issue WHERE org_id = ? AND issue_id = ?`, p.orgID, id).Scan(&parent)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return parent.String, err == nil, err
}

func (p issuesSQL) LiveChildren(ctx context.Context, id string) ([]issues.Issue, error) {
	return subIssues(ctx, p.q, p.orgID, id)
}

// subIssues lists an issue's live sub-issues by number.
func subIssues(ctx context.Context, q Querier, orgID, id string) ([]issues.Issue, error) {
	return readIssues(ctx, q, `SELECT `+issueCols+` `+issueFrom+`
		  WHERE i.org_id = ? AND i.parent_id = ? AND i.trash_unit_id IS NULL ORDER BY i.number`, orgID, id)
}

func (p issuesSQL) Descendants(ctx context.Context, id string) ([]issues.Issue, error) {
	return readIssues(ctx, p.q, `WITH RECURSIVE sub(id, depth) AS (
		  SELECT issue_id, 1 FROM issue WHERE org_id = ?1 AND parent_id = ?2 AND trash_unit_id IS NULL
		  UNION ALL
		  SELECT x.issue_id, sub.depth + 1 FROM issue x JOIN sub ON x.parent_id = sub.id
		   WHERE x.org_id = ?1 AND x.trash_unit_id IS NULL AND sub.depth < `+fmt.Sprint(issues.MaxDepth)+`)
		SELECT `+issueCols+` `+issueFrom+` JOIN sub ON sub.id = i.issue_id
		 WHERE i.org_id = ?1 ORDER BY sub.depth, i.number`, p.orgID, id)
}

func readIssues(ctx context.Context, q Querier, query string, args ...any) ([]issues.Issue, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []issues.Issue{}
	for rows.Next() {
		i, err := scanIssue(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

func (p issuesSQL) ProjectMembers(ctx context.Context, projectID string) ([]issues.Member, error) {
	pr, ok, err := p.Project(ctx, projectID)
	if err != nil || !ok {
		return nil, err
	}
	return projectMembers(ctx, p.m, p.orgID, pr.WorkspaceID, projectID)
}

// projectMembers reads, from instance.db, the users holding a role on the
// org, the workspace or the project: never root, never deactivated.
func projectMembers(ctx context.Context, m *Manager, orgID, workspaceID, projectID string) ([]issues.Member, error) {
	out := []issues.Member{}
	err := m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		rows, err := q.QueryContext(ctx, `
			SELECT DISTINCT u.user_id, u.username FROM grants g JOIN users u ON u.user_id = g.user_id
			 WHERE g.org_id = ?1 AND u.is_root = 0 AND u.deactivated_at IS NULL
			   AND ((g.resource_kind = 'org' AND g.resource_id = ?1)
			     OR (g.resource_kind = 'workspace' AND g.resource_id = ?2)
			     OR (g.resource_kind = 'project' AND g.resource_id = ?3))
			 ORDER BY u.username_fold, u.user_id`, orgID, workspaceID, projectID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var mb issues.Member
			if err := rows.Scan(&mb.UserID, &mb.Username); err != nil {
				return err
			}
			out = append(out, mb)
		}
		return rows.Err()
	})
	return out, err
}

func (p issuesSQL) SetDescription(ctx context.Context, id string, content json.RawMessage) error {
	return p.exec(ctx, `UPDATE issue SET description = ? WHERE org_id = ? AND issue_id = ?`, string(content), p.orgID, id)
}

func (p issuesSQL) IssueIDByKey(ctx context.Context, key string) (string, bool, error) {
	return issueIDByKey(ctx, p.q, p.orgID, key)
}

func (p issuesSQL) PageIDByPath(ctx context.Context, workspaceID, path string) (string, bool, error) {
	return pageIDByPath(ctx, p.q, p.orgID, workspaceID, path)
}

func (p issuesSQL) SectionPageContent(ctx context.Context, pageID string) (json.RawMessage, bool, error) {
	return sectionPageContent(ctx, p.q, p.orgID, pageID)
}

func (p issuesSQL) FileOwner(ctx context.Context, fileID string) (string, string, bool, error) {
	return fileOwner(ctx, p.q, p.orgID, fileID)
}

func (p issuesSQL) ItemReferences(ctx context.Context, kind, itemID, fileID string) (bool, error) {
	return itemReferences(ctx, p.q, p.orgID, kind, itemID, fileID)
}

func (p issuesSQL) FileReferrers(ctx context.Context, fileID string, versions bool) ([]files.Item, error) {
	return fileReferrers(ctx, p.q, p.orgID, fileID, versions)
}

func (p issuesSQL) Bump(ctx context.Context, kind, id string, content bool, at time.Time) error {
	switch kind {
	case issues.KindProject:
		return p.exec(ctx, `UPDATE project SET revision = revision + 1, updated_at = ? WHERE org_id = ? AND project_id = ?`,
			fmtTime(at), p.orgID, id)
	case issues.KindIssue:
		inc := 0
		if content {
			inc = 1
		}
		return p.exec(ctx,
			`UPDATE issue SET revision = revision + 1, content_revision = content_revision + ?, updated_at = ?
			  WHERE org_id = ? AND issue_id = ?`, inc, fmtTime(at), p.orgID, id)
	}
	return fmt.Errorf("sqlite: no issues item kind %q", kind)
}

// ---- read side --------------------------------------------------------------

// IssuesStore is issues.Store over the file manager.
type IssuesStore struct{ m *Manager }

func (s IssuesStore) DoneToday(ctx context.Context, orgID, projectID, userID string, start, end time.Time) (count int, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		return q.QueryRowContext(ctx, `SELECT count(*) `+issueFrom+` JOIN status s ON s.status_id = i.status_id
			WHERE i.org_id = ? AND i.project_id = ? AND i.assignee_id = ? AND i.trash_unit_id IS NULL
			AND s.category = ? AND i.done_at >= ? AND i.done_at < ?`, orgID, projectID, userID, issues.CategoryDone, fmtTime(start), fmtTime(end)).Scan(&count)
	})
	return count, err
}

func (s IssuesStore) Workspaces(ctx context.Context, orgID string) ([]issues.TodayWorkspace, error) {
	out := []issues.TodayWorkspace{}
	err := s.m.Read(ctx, pipeline.OrgFile(orgID), func(q Querier) error {
		rows, err := q.QueryContext(ctx, `SELECT workspace_id, name FROM workspace WHERE org_id = ? AND trash_unit_id IS NULL ORDER BY created_at, workspace_id`, orgID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var w issues.TodayWorkspace
			if err := rows.Scan(&w.ID, &w.Name); err != nil {
				return err
			}
			out = append(out, w)
		}
		return rows.Err()
	})
	return out, err
}

// NewIssuesStore returns the issues module's read-side store.
func NewIssuesStore(m *Manager) IssuesStore { return IssuesStore{m} }

var _ issues.Store = IssuesStore{}

// read runs fn on a read snapshot of the org file; a missing file reads as
// nothing found.
func (s IssuesStore) read(ctx context.Context, orgID string, fn func(Querier) error) error {
	err := s.m.Read(ctx, pipeline.OrgFile(orgID), fn)
	var pe *pipeline.Error
	if errors.As(err, &pe) && pe.Code == pipeline.CodeNotFound {
		return nil
	}
	return err
}

func (s IssuesStore) WorkspaceLive(ctx context.Context, orgID, workspaceID string) (bool, error) {
	var live bool
	err := s.read(ctx, orgID, func(q Querier) (err error) {
		live, err = workspaceLive(ctx, q, orgID, workspaceID)
		return err
	})
	return live, err
}

func (s IssuesStore) Projects(ctx context.Context, orgID, workspaceID, after string, limit int) ([]issues.Project, error) {
	var out []issues.Project
	err := s.read(ctx, orgID, func(q Querier) error {
		rows, err := q.QueryContext(ctx,
			`SELECT `+projectCols+` FROM project p `+liveProjectJoin+`
			  WHERE p.org_id = ? AND p.workspace_id = ? AND p.trash_unit_id IS NULL
			    AND (? = '' OR (p.created_at, p.project_id) > (SELECT created_at, project_id FROM project WHERE project_id = ?))
			  ORDER BY p.created_at, p.project_id LIMIT ?`, orgID, workspaceID, after, after, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			pr, err := scanProject(rows)
			if err != nil {
				return err
			}
			out = append(out, pr)
		}
		return rows.Err()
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

func (s IssuesStore) Issues(ctx context.Context, orgID, projectID string, f issues.IssueFilter, limit int) ([]issues.Issue, []any, error) {
	var out []issues.Issue
	var keys []any
	err := s.read(ctx, orgID, func(q Querier) error {
		where, args := issueWhere(orgID, projectID, f)
		key := sortKey(f)
		dir, cmp := "ASC", ">"
		if f.Desc {
			dir, cmp = "DESC", "<"
		}
		if f.After > 0 {
			// Keyset: past the cursor's key, or level with it and older. The
			// key is the one read with the previous page, so an edit to that
			// issue since neither skips nor repeats anything.
			where += ` AND (` + key + ` ` + cmp + ` @akey OR (` + key + ` = @akey AND i.number < @after))`
			args = append(args, sql.Named("after", f.After), sql.Named("akey", f.AfterKey))
		}
		args = append(args, sql.Named("limit", limit))
		rows, err := q.QueryContext(ctx, `SELECT `+issueCols+`, `+key+` `+issueFrom+` WHERE `+where+
			` ORDER BY `+key+` `+dir+`, i.number DESC LIMIT @limit`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		out, keys = []issues.Issue{}, []any{}
		for rows.Next() {
			var k any
			i, err := scanIssue(rows, &k)
			if err != nil {
				return err
			}
			if b, ok := k.([]byte); ok {
				k = string(b)
			}
			out, keys = append(out, i), append(keys, k)
		}
		return rows.Err()
	})
	return out, keys, err
}

func (s IssuesStore) IssueGroups(ctx context.Context, orgID, projectID string, f issues.IssueFilter, group string) (map[string]int, error) {
	value, join := "", ""
	switch group {
	case issues.GroupStatus:
		value = `i.status_id`
	case issues.GroupType:
		value = `i.type_id`
	case issues.GroupAssignee:
		value = `COALESCE(i.assignee_id, '')`
	case issues.GroupPriority:
		value = `i.priority`
	case issues.GroupLabel:
		value, join = `COALESCE(gl.label_id, '')`, ` LEFT JOIN issue_label gl ON gl.issue_id = i.issue_id`
	default:
		return nil, fmt.Errorf("sqlite: no issue group %q", group)
	}
	out := map[string]int{}
	err := s.read(ctx, orgID, func(q Querier) error {
		where, args := issueWhere(orgID, projectID, f)
		rows, err := q.QueryContext(ctx, `SELECT `+value+`, count(*) `+issueFrom+join+` WHERE `+where+` GROUP BY 1`, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v string
			var n int
			if err := rows.Scan(&v, &n); err != nil {
				return err
			}
			out[v] = n
		}
		return rows.Err()
	})
	return out, err
}

// issueWhere is the WHERE clause of a project's filtered issue list: fixed
// SQL with every value bound by name (lists as JSON arrays read through
// json_each), never written into the text.
func issueWhere(orgID, projectID string, f issues.IssueFilter) (string, []any) {
	where := []string{`i.org_id = @org`, `i.project_id = @project`, `i.trash_unit_id IS NULL`}
	args := []any{sql.Named("org", orgID), sql.Named("project", projectID),
		sql.Named("sorder", jsonList(f.StatusOrder)), sql.Named("torder", jsonList(f.TypeOrder)),
		sql.Named("aorder", jsonList(f.AssigneeOrder))}
	in := func(name, col string, vs []string) {
		if len(vs) > 0 {
			where = append(where, col+` IN (SELECT value FROM json_each(@`+name+`))`)
			args = append(args, sql.Named(name, jsonList(vs)))
		}
	}
	in("statuses", `i.status_id`, f.StatusIDs)
	in("types", `i.type_id`, f.TypeIDs)
	in("priorities", `i.priority`, f.Priorities)
	if len(f.AssigneeIDs) > 0 || f.Unassigned {
		var or []string
		if len(f.AssigneeIDs) > 0 {
			or = append(or, `i.assignee_id IN (SELECT value FROM json_each(@assignees))`)
			args = append(args, sql.Named("assignees", jsonList(f.AssigneeIDs)))
		}
		if f.Unassigned {
			or = append(or, `i.assignee_id IS NULL`)
		}
		where = append(where, `(`+strings.Join(or, ` OR `)+`)`)
	}
	if len(f.LabelIDs) > 0 || f.NoLabel {
		var or []string
		if len(f.LabelIDs) > 0 {
			or = append(or, `EXISTS (SELECT 1 FROM issue_label fl WHERE fl.issue_id = i.issue_id
			   AND fl.label_id IN (SELECT value FROM json_each(@labels)))`)
			args = append(args, sql.Named("labels", jsonList(f.LabelIDs)))
		}
		if f.NoLabel {
			or = append(or, `NOT EXISTS (SELECT 1 FROM issue_label fl WHERE fl.issue_id = i.issue_id)`)
		}
		where = append(where, `(`+strings.Join(or, ` OR `)+`)`)
	}
	if len(f.Due) > 0 {
		var or []string
		for _, d := range f.Due {
			switch d {
			case issues.DueOverdue:
				or = append(or, `(i.due_date < @today AND NOT EXISTS (SELECT 1 FROM status ds
				   WHERE ds.status_id = i.status_id AND ds.category = '`+issues.CategoryDone+`'))`)
			case issues.DueToday:
				or = append(or, `i.due_date = @today`)
			case issues.DueWeek:
				or = append(or, `(i.due_date >= @today AND i.due_date <= @weekend)`)
			case issues.DueNone:
				or = append(or, `i.due_date IS NULL`)
			case issues.DueAny:
				or = append(or, `i.due_date IS NOT NULL`)
			}
		}
		where = append(where, `(`+strings.Join(or, ` OR `)+`)`)
		args = append(args, sql.Named("today", f.Today), sql.Named("weekend", f.WeekEnd))
	}
	if f.Text != "" {
		// A substring, case ignored; % _ and \ in the text match themselves.
		where = append(where, `i.title LIKE @text ESCAPE '\'`)
		args = append(args, sql.Named("text", "%"+likeEscaper.Replace(f.Text)+"%"))
	}
	return strings.Join(where, ` AND `), args
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// jsonList is a list as a JSON array, for json_each.
func jsonList(vs []string) string {
	if vs == nil {
		vs = []string{}
	}
	b, _ := json.Marshal(vs)
	return string(b)
}

// sortKey is the SQL expression a filtered list sorts by. Ranks come from
// the display orders bound in issueWhere; empty values (no due date, no
// priority, no assignee) sort last in either direction.
func sortKey(f issues.IssueFilter) string {
	last := func(asc, desc string) string {
		if f.Desc {
			return desc
		}
		return asc
	}
	rank := func(order, col string) string {
		return `(SELECT CAST(key AS INTEGER) FROM json_each(@` + order + `) WHERE value = ` + col + `)`
	}
	switch f.Sort {
	case issues.SortTitle:
		return `(i.title COLLATE NOCASE)`
	case issues.SortStatus:
		return `COALESCE(` + rank("sorder", "i.status_id") + `, -1)`
	case issues.SortType:
		return `COALESCE(` + rank("torder", "i.type_id") + `, -1)`
	case issues.SortPriority:
		return `(CASE i.priority WHEN 'low' THEN 1 WHEN 'medium' THEN 2 WHEN 'high' THEN 3 WHEN 'urgent' THEN 4 ELSE ` +
			last("5", "0") + ` END)`
	case issues.SortAssignee:
		// Members by username, then people who left, then no one.
		return `COALESCE(` + rank("aorder", "i.assignee_id") + `, CASE WHEN i.assignee_id IS NULL THEN ` +
			last("1000001", "-2") + ` ELSE ` + last("1000000", "-1") + ` END)`
	case issues.SortDue:
		return `COALESCE(i.due_date, '` + last("9999-99-99", "") + `')`
	case issues.SortCreated:
		return `i.created_at`
	case issues.SortUpdated:
		return `i.updated_at`
	case issues.SortManual:
		return `i.rank`
	}
	return `i.number`
}

func (s IssuesStore) ProjectMembers(ctx context.Context, orgID, workspaceID, projectID string) ([]issues.Member, error) {
	return projectMembers(ctx, s.m, orgID, workspaceID, projectID)
}

func (s IssuesStore) Usernames(ctx context.Context, ids []string) (map[string]string, error) {
	out := make(map[string]string, len(ids))
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		for _, id := range ids {
			if _, done := out[id]; done {
				continue
			}
			var name string
			err := q.QueryRowContext(ctx, `SELECT username FROM users WHERE user_id = ?`, id).Scan(&name)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			out[id] = name
		}
		return nil
	})
	return out, err
}

func (s IssuesStore) IssueByID(ctx context.Context, orgID, issueID string) (i issues.Issue, ok bool, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		i, ok, err = issuesSQL{q: q, orgID: orgID}.Issue(ctx, issueID)
		return err
	})
	return i, ok, err
}

func (s IssuesStore) IssueSummaries(ctx context.Context, orgID string, ids []string) ([]issues.IssueSummary, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	filter, args, err := idFilter("i.issue_id", ids)
	if err != nil {
		return nil, err
	}
	var out []issues.IssueSummary
	err = s.read(ctx, orgID, func(q Querier) error {
		rows, err := q.QueryContext(ctx,
			`SELECT i.issue_id, p.key_prefix || '-' || i.number, i.title, i.status_id `+issueFrom+`
			  WHERE i.org_id = ? AND i.trash_unit_id IS NULL`+filter+` ORDER BY i.issue_id`, append([]any{orgID}, args...)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var i issues.IssueSummary
			if err := rows.Scan(&i.ID, &i.Key, &i.Title, &i.StatusID); err != nil {
				return err
			}
			out = append(out, i)
		}
		return rows.Err()
	})
	return out, err
}

func (s IssuesStore) SubIssues(ctx context.Context, orgID, issueID string) (out []issues.Issue, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		out, err = subIssues(ctx, q, orgID, issueID)
		return err
	})
	return out, err
}

func (s IssuesStore) IssueByNumber(ctx context.Context, orgID, projectID string, number int64) (issues.IssueDetail, bool, error) {
	var d issues.IssueDetail
	found := false
	err := s.read(ctx, orgID, func(q Querier) error {
		var content string
		i, err := scanIssue(q.QueryRowContext(ctx,
			`SELECT `+issueCols+`, i.description `+issueFrom+`
			  WHERE i.org_id = ? AND i.project_id = ? AND i.number = ? AND i.trash_unit_id IS NULL`, orgID, projectID, number),
			&content)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		d = issues.IssueDetail{Issue: i, Description: json.RawMessage(content)}
		found = true
		return nil
	})
	return d, found, err
}
