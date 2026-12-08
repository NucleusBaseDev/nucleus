package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
)

// The lookups behind the references an agent writes (AD-9): an issue by its
// PREFIX-N key and a page by its path. The kb and issues ports share them.
// Both find only live items.

func issueIDByKey(ctx context.Context, q Querier, orgID, key string) (string, bool, error) {
	prefix, number, ok := issues.ParseKey(key)
	if !ok {
		return "", false, nil
	}
	var id string
	err := q.QueryRowContext(ctx,
		`SELECT i.issue_id `+issueFrom+` WHERE i.org_id = ? AND p.key_prefix = ? AND i.number = ? AND i.trash_unit_id IS NULL`,
		orgID, prefix, number).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return id, err == nil, err
}

// sectionPageContent is the content of a live page whose workspace is live
// with its KB enabled: the page a section link by heading reads.
func sectionPageContent(ctx context.Context, q Querier, orgID, pageID string) (json.RawMessage, bool, error) {
	var content string
	err := q.QueryRowContext(ctx,
		`SELECT p.content FROM page p JOIN workspace w ON w.org_id = p.org_id AND w.workspace_id = p.workspace_id
		  WHERE p.org_id = ? AND p.page_id = ? AND p.trash_unit_id IS NULL
		    AND w.trash_unit_id IS NULL AND w.kb_enabled = 1`, orgID, pageID).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return json.RawMessage(content), true, nil
}

// pageIDByPath finds the page at path: folder names and the page's name,
// separated by "/", ignoring case. The path starts at the workspace's Home,
// which may be named ("Home/…"); or at a workspace named first.
func pageIDByPath(ctx context.Context, q Querier, orgID, workspaceID, path string) (string, bool, error) {
	var names []string
	for _, s := range strings.Split(path, "/") {
		if s = strings.TrimSpace(s); s != "" {
			names = append(names, kb.FoldName(s))
		}
	}
	if len(names) == 0 {
		return "", false, nil
	}
	id, ok, err := pageBelowHome(ctx, q, orgID, workspaceID, names)
	if err != nil || ok || len(names) < 2 {
		return id, ok, err
	}
	if names[0] == kb.FoldName("Home") {
		if id, ok, err = pageBelowHome(ctx, q, orgID, workspaceID, names[1:]); err != nil || ok {
			return id, ok, err
		}
	}
	rows, err := q.QueryContext(ctx,
		`SELECT workspace_id, name FROM workspace WHERE org_id = ? AND trash_unit_id IS NULL ORDER BY workspace_id`, orgID)
	if err != nil {
		return "", false, err
	}
	var named []string
	for rows.Next() {
		var wsID, name string
		if err := rows.Scan(&wsID, &name); err != nil {
			rows.Close()
			return "", false, err
		}
		if kb.FoldName(strings.TrimSpace(name)) == names[0] {
			named = append(named, wsID)
		}
	}
	if err := rows.Close(); err != nil {
		return "", false, err
	}
	if err := rows.Err(); err != nil {
		return "", false, err
	}
	// Two workspaces of one name make the path ambiguous: unresolved.
	if len(named) != 1 {
		return "", false, nil
	}
	return pageBelowHome(ctx, q, orgID, named[0], names[1:])
}

// pageBelowHome walks folded names from the Home of a workspace whose KB is
// enabled: all but the last are folders.
func pageBelowHome(ctx context.Context, q Querier, orgID, workspaceID string, names []string) (string, bool, error) {
	one := func(query string, args ...any) (string, bool, error) {
		var id string
		err := q.QueryRowContext(ctx, query, args...).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return "", false, nil
		}
		return id, err == nil, err
	}
	folder, ok, err := one(`SELECT f.folder_id FROM folder f
		  JOIN workspace w ON w.workspace_id = f.workspace_id AND w.trash_unit_id IS NULL AND w.kb_enabled = 1
		 WHERE f.org_id = ? AND f.workspace_id = ? AND f.is_home = 1 AND f.trash_unit_id IS NULL`, orgID, workspaceID)
	if err != nil || !ok {
		return "", false, err
	}
	for _, name := range names[:len(names)-1] {
		folder, ok, err = one(`SELECT folder_id FROM folder
			 WHERE org_id = ? AND parent_id = ? AND name_fold = ? AND trash_unit_id IS NULL`, orgID, folder, name)
		if err != nil || !ok {
			return "", false, err
		}
	}
	return one(`SELECT page_id FROM page WHERE org_id = ? AND folder_id = ? AND name_fold = ? AND trash_unit_id IS NULL`,
		orgID, folder, names[len(names)-1])
}
