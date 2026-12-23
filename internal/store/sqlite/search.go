package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/search"
)

// The search module's index (AD-24): the write port on one org file and the
// read-side Store.

func init() {
	RegisterPort(search.PortSearch, func(q Querier, f pipeline.FileRef, _ *Manager) any {
		return searchSQL{q: q, orgID: f.OrgID}
	})
}

type searchSQL struct {
	q     Querier
	orgID string
}

var _ search.Port = searchSQL{}

func (p searchSQL) Blocks(ctx context.Context, kind, id string) (map[string]string, error) {
	rows, err := p.q.QueryContext(ctx, `SELECT block_id, body FROM search_block
		WHERE item_kind = ? AND item_id = ? AND block_id <> ''`, kind, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var block, body string
		if err := rows.Scan(&block, &body); err != nil {
			return nil, err
		}
		out[block] = body
	}
	return out, rows.Err()
}

func (p searchSQL) WriteBlocks(ctx context.Context, kind, id string, put []search.Block, del []string) error {
	for _, b := range put {
		if _, err := p.q.ExecContext(ctx, `INSERT INTO search_block (org_id, item_kind, item_id, block_id, body)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (item_kind, item_id, block_id) DO UPDATE SET body = excluded.body`,
			p.orgID, kind, id, b.ID, b.Text); err != nil {
			return err
		}
	}
	if len(del) == 0 {
		return nil
	}
	ids, err := json.Marshal(del)
	if err != nil {
		return err
	}
	_, err = p.q.ExecContext(ctx, `DELETE FROM search_block WHERE item_kind = ? AND item_id = ?
		AND block_id IN (SELECT value FROM json_each(?))`, kind, id, string(ids))
	return err
}

func (p searchSQL) SyncTitle(ctx context.Context, kind, id string) error {
	var q string
	switch kind {
	case search.KindPage:
		q = `SELECT name FROM page WHERE page_id = ?`
	case search.KindIssue:
		q = `SELECT title FROM issue WHERE issue_id = ?`
	default:
		return fmt.Errorf("search: unknown item kind %q", kind)
	}
	var title string
	err := p.q.QueryRowContext(ctx, q, id).Scan(&title)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = p.q.ExecContext(ctx, `DELETE FROM search_block WHERE item_kind = ? AND item_id = ?`, kind, id)
		return err
	}
	if err != nil {
		return err
	}
	// Only a changed title is rewritten: most writes keep it.
	_, err = p.q.ExecContext(ctx, `INSERT INTO search_block (org_id, item_kind, item_id, block_id, title)
		VALUES (?, ?, ?, '', ?)
		ON CONFLICT (item_kind, item_id, block_id) DO UPDATE SET title = excluded.title WHERE title <> excluded.title`,
		p.orgID, kind, id, title)
	return err
}

// backfillSearch indexes every page and issue of a file created before the
// index existed (migration 18), with the search module's own rules.
func backfillSearch(ctx context.Context, tx *sql.Tx) error {
	var orgID string
	err := tx.QueryRowContext(ctx, `SELECT org_id FROM org LIMIT 1`).Scan(&orgID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var items []search.BackfillItem
	for _, q := range []struct{ kind, sql string }{
		{search.KindPage, `SELECT page_id, content FROM page WHERE org_id = ?`},
		{search.KindIssue, `SELECT issue_id, description FROM issue WHERE org_id = ?`},
	} {
		rows, err := tx.QueryContext(ctx, q.sql, orgID)
		if err != nil {
			return err
		}
		for rows.Next() {
			it := search.BackfillItem{Kind: q.kind}
			var content string
			if err := rows.Scan(&it.ID, &content); err != nil {
				rows.Close()
				return err
			}
			it.Content = []byte(content)
			items = append(items, it)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
	}
	return search.Backfill(ctx, searchSQL{q: tx, orgID: orgID}, items)
}

// SearchStore is the search module's read side.
type SearchStore struct{ m *Manager }

// NewSearchStore returns the search module's read-side store.
func NewSearchStore(m *Manager) SearchStore { return SearchStore{m} }

var _ search.Store = SearchStore{}

// Rows of both kinds, in one shape: kind, id, title, key, workspace id and
// name, container (KB or project) id, project id and name, folder id and
// name, snippet, rank and whether the row is a title row. Each kind's
// joins are the NotTrashed rule (AD-28): live items under live containers,
// pages only in an enabled KB. ?1 is the org, ?2 the workspace filter and
// ?3 the project filter (JSON arrays, '[]' for all); a project filter
// leaves pages out.
const (
	searchPageJoins = `JOIN folder f ON f.folder_id = p.folder_id
		JOIN workspace w ON w.workspace_id = p.workspace_id AND w.trash_unit_id IS NULL AND w.kb_enabled = 1
		WHERE p.org_id = ?1 AND p.trash_unit_id IS NULL
		  AND (?2 = '[]' OR p.workspace_id IN (SELECT value FROM json_each(?2)))
		  AND ?3 = '[]'`
	searchIssueJoins = `JOIN project pr ON pr.project_id = i.project_id AND pr.trash_unit_id IS NULL
		JOIN workspace w ON w.workspace_id = pr.workspace_id AND w.trash_unit_id IS NULL
		WHERE i.org_id = ?1 AND i.trash_unit_id IS NULL
		  AND (?2 = '[]' OR pr.workspace_id IN (SELECT value FROM json_each(?2)))
		  AND (?3 = '[]' OR i.project_id IN (SELECT value FROM json_each(?3)))`
	searchPageCols  = `'page', p.page_id, p.name, '', w.workspace_id, w.name, f.kb_id, '', '', p.folder_id, f.name`
	searchIssueCols = `'issue', i.issue_id, i.title, pr.key_prefix || '-' || i.number, w.workspace_id, w.name,
		pr.project_id, pr.project_id, pr.name, '', ''`
	// searchExact ranks every match of ?4: used while matches are few.
	searchExact = `SELECT rowid AS id, bm25(search_fts, 8.0, 1.0) AS r FROM search_fts WHERE search_fts MATCH ?4`
	// searchBroad bounds the ranking of a match too broad to rank whole (a
	// query still being typed): the best title matches and the newest text
	// matches. ?6 is ?4 limited to titles.
	searchBroad = `SELECT * FROM (SELECT rowid AS id, bm25(search_fts, 8.0, 1.0) AS r FROM search_fts
			WHERE search_fts MATCH ?6 ORDER BY r LIMIT 300)
		UNION SELECT * FROM (SELECT rowid, bm25(search_fts, 8.0, 1.0) FROM search_fts
			WHERE search_fts MATCH ?4 ORDER BY rowid DESC LIMIT 2000)`
	// searchRows joins the candidate rows (cand: index row and rank) to
	// their items, filters and NotTrashed rules; ?7 is the kind filter ('' for
	// both). The matching row (0 for the item's title) and the rank close
	// each row.
	searchRows = `SELECT ` + searchPageCols + `, CASE b.block_id WHEN '' THEN 0 ELSE b.id END, c.r
		FROM cand c CROSS JOIN search_block b ON b.id = c.id AND b.item_kind = 'page' AND ?7 IN ('', 'page') CROSS JOIN page p ON p.page_id = b.item_id ` + searchPageJoins + `
		UNION ALL SELECT ` + searchIssueCols + `, CASE b.block_id WHEN '' THEN 0 ELSE b.id END, c.r
		FROM cand c CROSS JOIN search_block b ON b.id = c.id AND b.item_kind = 'issue' AND ?7 IN ('', 'issue') CROSS JOIN issue i ON i.issue_id = b.item_id ` + searchIssueJoins + `
		ORDER BY 13 LIMIT ?5`
)

// broadMatches is how many matching rows are ranked whole; past it a
// search ranks a bounded set (searchBroad).
const broadMatches = 20000

func (s SearchStore) Search(ctx context.Context, orgID string, q search.Query) ([]search.Row, error) {
	ws, err := json.Marshal(nonNil(q.WorkspaceIDs))
	if err != nil {
		return nil, err
	}
	prs, err := json.Marshal(nonNil(q.ProjectIDs))
	if err != nil {
		return nil, err
	}
	var out []search.Row
	err = s.m.Read(ctx, pipeline.OrgFile(orgID), func(db Querier) error {
		if q.KeyPrefix != "" && q.Kind != search.KindPage {
			rows, err := readSearchRows(ctx, db, `SELECT `+searchIssueCols+`, 0, 0 FROM issue i `+searchIssueJoins+`
				AND pr.key_prefix = ?4 AND i.number = ?5`, orgID, string(ws), string(prs), q.KeyPrefix, q.KeyNumber)
			if err != nil {
				return err
			}
			out = append(out, rows...)
		}
		if q.Match == "" {
			return nil
		}
		var n int
		if err := db.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM search_fts WHERE search_fts MATCH ? LIMIT ?)`,
			q.Match, broadMatches+1).Scan(&n); err != nil {
			return err
		}
		find := func(cand string) ([]search.Row, error) {
			return readSearchRows(ctx, db, `WITH cand AS MATERIALIZED (`+cand+`) `+searchRows,
				orgID, string(ws), string(prs), q.Match, q.Limit, "{title} : ("+q.Match+")", q.Kind)
		}
		var rows []search.Row
		if n <= broadMatches {
			rows, err = find(searchExact)
		} else if rows, err = find(searchBroad); err == nil && len(rows) < search.MaxResults &&
			(q.Kind != "" || len(q.WorkspaceIDs) > 0 || len(q.ProjectIDs) > 0) {
			// A filter can leave the bounded set short: rank them all.
			rows, err = find(searchExact)
		}
		if err != nil {
			return err
		}
		out = append(out, rows...)
		return nil
	})
	var pe *pipeline.Error
	if errors.As(err, &pe) && pe.Code == pipeline.CodeNotFound {
		return nil, nil
	}
	return out, err
}

func readSearchRows(ctx context.Context, q Querier, query string, args ...any) ([]search.Row, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []search.Row
	for rows.Next() {
		var r search.Row
		var rank float64
		if err := rows.Scan(&r.Kind, &r.ID, &r.Title, &r.Key, &r.WorkspaceID, &r.WorkspaceName, &r.ContainerID,
			&r.ProjectID, &r.ProjectName, &r.FolderID, &r.FolderName, &r.Block, &rank); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s SearchStore) Snippets(ctx context.Context, orgID, match string, blocks []int64) (map[int64]string, error) {
	ids, err := json.Marshal(blocks)
	if err != nil {
		return nil, err
	}
	out := map[int64]string{}
	err = s.m.Read(ctx, pipeline.OrgFile(orgID), func(db Querier) error {
		rows, err := db.QueryContext(ctx, `SELECT rowid, snippet(search_fts, 1, char(1), char(2), '…', 12) FROM search_fts
			WHERE search_fts MATCH ? AND rowid IN (SELECT value FROM json_each(?))`, match, string(ids))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var snip string
			if err := rows.Scan(&id, &snip); err != nil {
				return err
			}
			out[id] = snip
		}
		return rows.Err()
	})
	return out, err
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
