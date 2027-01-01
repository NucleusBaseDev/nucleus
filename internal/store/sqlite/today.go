package sqlite

import (
	"context"
	"database/sql"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// Today of internal/issues: the reads of its groups, and the users' visits.

var _ issues.VisitPort = issuesSQL{}

func scanTodayWorkspace(row scanner) (issues.TodayWorkspace, error) {
	var w issues.TodayWorkspace
	err := row.Scan(&w.ID, &w.Name)
	return w, err
}

func (s IssuesStore) Workspaces(ctx context.Context, orgID string) ([]issues.TodayWorkspace, error) {
	out := []issues.TodayWorkspace{}
	err := s.read(ctx, orgID, func(q Querier) (err error) {
		out, err = queryList(ctx, q, scanTodayWorkspace,
			`SELECT workspace_id, name FROM workspace WHERE org_id = ? AND trash_unit_id IS NULL ORDER BY created_at, workspace_id`, orgID)
		return err
	})
	return out, err
}

func (s IssuesStore) DoneToday(ctx context.Context, orgID string, projectIDs []string, userID string, start, end time.Time) (count int, last *issues.TodayDone, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		// The one row holds the latest issue, and the count of them all.
		return eachRow(ctx, q, func(row scanner) error {
			last = &issues.TodayDone{}
			return row.Scan(&count, &last.Key, &last.Title)
		}, `
			SELECT count(*) OVER (), p.key_prefix || '-' || i.number, i.title
			  FROM issue i JOIN status s ON s.status_id = i.status_id JOIN project p ON p.project_id = i.project_id
			 WHERE i.org_id = ? AND i.assignee_id = ? AND i.done_at >= ? AND i.done_at < ? AND i.trash_unit_id IS NULL
			   AND s.category = ? AND i.project_id IN (SELECT value FROM json_each(?))
			 ORDER BY i.done_at DESC, i.issue_id DESC LIMIT 1`,
			orgID, userID, fmtTime(start), fmtTime(end), issues.CategoryDone, jsonList(projectIDs))
	})
	return count, last, err
}

func scanTodayIssue(row scanner) (issues.TodayIssue, error) {
	var i issues.TodayIssue
	var since string
	var claimed sql.NullString
	err := row.Scan(&i.ID, &i.ProjectID, &i.AssigneeID, &i.DueDate, &i.Waits, &since, &claimed)
	if err != nil {
		return i, err
	}
	if i.StatusSince, err = parseTime(since); err != nil {
		return i, err
	}
	i.ClaimedAt, err = parseNullTime(claimed)
	return i, err
}

// TodayIssues finds the ids by three ways, each through an index, and reads
// what sorts them into groups for those alone: most issues are in no group.
func (s IssuesStore) TodayIssues(ctx context.Context, orgID string, projectIDs []string, userID, date string) ([]issues.TodayIssue, error) {
	var out []issues.TodayIssue
	err := s.read(ctx, orgID, func(q Querier) (err error) {
		out, err = queryRows(ctx, q, scanTodayIssue, `
			WITH found (issue_id) AS (
			    SELECT issue_id FROM issue WHERE assignee_id = ?2 AND due_date <= ?3
			    UNION
			    SELECT i.issue_id FROM status s CROSS JOIN issue i ON i.project_id = s.project_id AND i.status_id = s.status_id
			     WHERE s.waits_for_person = 1 AND i.trash_unit_id IS NULL
			    UNION
			    SELECT issue_id FROM issue_claim)
			SELECT i.issue_id, i.project_id, COALESCE(i.assignee_id, ''), COALESCE(i.due_date, ''), s.waits_for_person,
			       COALESCE(i.status_changed_at, i.created_at), c.claimed_at
			  FROM found f
			  CROSS JOIN issue i ON i.issue_id = f.issue_id
			  JOIN status s ON s.status_id = i.status_id
			  LEFT JOIN issue_claim c ON c.issue_id = i.issue_id
			 WHERE i.org_id = ?1 AND i.trash_unit_id IS NULL AND s.category <> ?4
			   AND i.project_id IN (SELECT value FROM json_each(?5))`,
			orgID, userID, date, issues.CategoryDone, jsonList(projectIDs))
		return err
	})
	return out, err
}

func (s IssuesStore) IssuesByID(ctx context.Context, orgID string, ids []string) ([]issues.Issue, error) {
	var out []issues.Issue
	err := s.read(ctx, orgID, func(q Querier) (err error) {
		out, err = readIssues(ctx, q, `SELECT `+issueCols+` `+issueFrom+`
			 WHERE i.org_id = ? AND i.trash_unit_id IS NULL AND i.issue_id IN (SELECT value FROM json_each(?))`, orgID, jsonList(ids))
		return err
	})
	return out, err
}

// ---- visits -----------------------------------------------------------------

func readVisits(ctx context.Context, q Querier, orgID, userID string) (map[string]issues.TodayVisit, error) {
	out := map[string]issues.TodayVisit{}
	err := eachRow(ctx, q, func(row scanner) error {
		var workspaceID, opened, since string
		if err := row.Scan(&workspaceID, &opened, &since); err != nil {
			return err
		}
		var v issues.TodayVisit
		var err error
		if v.OpenedAt, err = parseTime(opened); err != nil {
			return err
		}
		if v.Since, err = parseTime(since); err != nil {
			return err
		}
		out[workspaceID] = v
		return nil
	}, `SELECT v.workspace_id, v.opened_at, v.since_at FROM workspace w JOIN today_visit v ON v.workspace_id = w.workspace_id
	     WHERE v.org_id = ? AND v.user_id = ?`, orgID, userID)
	return out, err
}

func (s IssuesStore) TodayVisits(ctx context.Context, orgID, userID string) (out map[string]issues.TodayVisit, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		out, err = readVisits(ctx, q, orgID, userID)
		return err
	})
	return out, err
}

func (p issuesSQL) TodayVisits(ctx context.Context, userID string) (map[string]issues.TodayVisit, error) {
	return readVisits(ctx, p.q, p.orgID, userID)
}

func (p issuesSQL) LiveWorkspaces(ctx context.Context) ([]string, error) {
	return queryRows(ctx, p.q, scanText,
		`SELECT workspace_id FROM workspace WHERE org_id = ? AND trash_unit_id IS NULL ORDER BY created_at, workspace_id`, p.orgID)
}

func (p issuesSQL) SetTodayVisit(ctx context.Context, workspaceID, userID string, v issues.TodayVisit) error {
	_, err := p.q.ExecContext(ctx, `
		INSERT INTO today_visit (org_id, workspace_id, user_id, opened_at, since_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (workspace_id, user_id) DO UPDATE SET opened_at = excluded.opened_at, since_at = excluded.since_at`,
		p.orgID, workspaceID, userID, fmtTime(v.OpenedAt), fmtTime(v.Since))
	return err
}
