package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
)

// A project's issue list: its filters, sorts, pages and group counts.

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
		out, keys = []issues.Issue{}, []any{}
		return eachRow(ctx, q, func(row scanner) error {
			var k any
			i, err := scanIssue(row, &k)
			if err != nil {
				return err
			}
			if b, ok := k.([]byte); ok {
				k = string(b)
			}
			out, keys = append(out, i), append(keys, k)
			return nil
		}, `SELECT `+issueCols+`, `+key+` `+issueFrom+` WHERE `+where+
			` ORDER BY `+key+` `+dir+`, i.number DESC LIMIT @limit`, args...)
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
		return eachRow(ctx, q, func(row scanner) error {
			var v string
			var n int
			if err := row.Scan(&v, &n); err != nil {
				return err
			}
			out[v] = n
			return nil
		}, `SELECT `+value+`, count(*) `+issueFrom+join+` WHERE `+where+` GROUP BY 1`, args...)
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
