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

func scanIssue(sc scanner, extra ...any) (issues.Issue, error) {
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
	return queryList(ctx, q, func(row scanner) (issues.Issue, error) { return scanIssue(row) }, query, args...)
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

func scanTodayWorkspace(row scanner) (issues.TodayWorkspace, error) {
	var w issues.TodayWorkspace
	err := row.Scan(&w.ID, &w.Name)
	return w, err
}

func (s IssuesStore) Workspaces(ctx context.Context, orgID string) ([]issues.TodayWorkspace, error) {
	out := []issues.TodayWorkspace{}
	err := s.m.Read(ctx, pipeline.OrgFile(orgID), func(q Querier) (err error) {
		out, err = queryList(ctx, q, scanTodayWorkspace, `SELECT workspace_id, name FROM workspace WHERE org_id = ? AND trash_unit_id IS NULL ORDER BY created_at, workspace_id`, orgID)
		return err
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

func scanIssueSummary(row scanner) (issues.IssueSummary, error) {
	var i issues.IssueSummary
	err := row.Scan(&i.ID, &i.Key, &i.Title, &i.StatusID)
	return i, err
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
	err = s.read(ctx, orgID, func(q Querier) (err error) {
		out, err = queryRows(ctx, q, scanIssueSummary,
			`SELECT i.issue_id, p.key_prefix || '-' || i.number, i.title, i.status_id `+issueFrom+`
			  WHERE i.org_id = ? AND i.trash_unit_id IS NULL`+filter+` ORDER BY i.issue_id`, append([]any{orgID}, args...)...)
		return err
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
