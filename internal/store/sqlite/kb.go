package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Ports of internal/kb: the write port on one org file and the read-side
// Store. Every read skips trashed rows (trash_unit_id IS NULL).

func init() {
	RegisterPort(kb.PortKB, func(q Querier, f pipeline.FileRef, _ *Manager) any {
		return kbSQL{q: q, orgID: f.OrgID}
	})
}

type kbSQL struct {
	q     Querier
	orgID string
}

var _ kb.Port = kbSQL{}

const folderCols = `folder_id, workspace_id, kb_id, parent_id, name, is_home, COALESCE(purpose, ''), COALESCE(tag, ''),
	revision, created_by, created_at, updated_at`

func scanFolder(sc interface{ Scan(...any) error }) (kb.Folder, error) {
	var f kb.Folder
	var parent sql.NullString
	var created, updated string
	if err := sc.Scan(&f.ID, &f.WorkspaceID, &f.KBID, &parent, &f.Name, &f.IsHome, &f.Purpose, &f.Tag,
		&f.Revision, &f.CreatedBy, &created, &updated); err != nil {
		return f, err
	}
	if parent.Valid {
		f.ParentID = &parent.String
	}
	var err error
	if f.CreatedAt, err = parseTime(created); err != nil {
		return f, err
	}
	f.UpdatedAt, err = parseTime(updated)
	return f, err
}

const pageCols = `page_id, workspace_id, folder_id, name, COALESCE(tag, ''), is_template, revision, content_revision, created_by, created_at, updated_at`

func scanPageMeta(sc interface{ Scan(...any) error }, extra ...any) (kb.PageMeta, error) {
	var p kb.PageMeta
	var created, updated string
	dest := append([]any{&p.ID, &p.WorkspaceID, &p.FolderID, &p.Name, &p.Tag, &p.IsTemplate, &p.Revision, &p.ContentRevision, &p.CreatedBy, &created, &updated}, extra...)
	if err := sc.Scan(dest...); err != nil {
		return p, err
	}
	var err error
	if p.CreatedAt, err = parseTime(created); err != nil {
		return p, err
	}
	p.UpdatedAt, err = parseTime(updated)
	return p, err
}

func (p kbSQL) Folder(ctx context.Context, id string) (kb.Folder, bool, error) {
	f, err := scanFolder(p.q.QueryRowContext(ctx,
		`SELECT `+folderCols+` FROM folder WHERE org_id = ? AND folder_id = ? AND trash_unit_id IS NULL`, p.orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return kb.Folder{}, false, nil
	}
	return f, err == nil, err
}

func (p kbSQL) PageMeta(ctx context.Context, id string) (kb.PageMeta, bool, error) {
	m, err := scanPageMeta(p.q.QueryRowContext(ctx,
		`SELECT `+pageCols+` FROM page WHERE org_id = ? AND page_id = ? AND trash_unit_id IS NULL`, p.orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return kb.PageMeta{}, false, nil
	}
	return m, err == nil, err
}

func (p kbSQL) PageContent(ctx context.Context, id string) (json.RawMessage, int64, bool, error) {
	var content string
	var rev int64
	err := p.q.QueryRowContext(ctx,
		`SELECT content, content_revision FROM page WHERE org_id = ? AND page_id = ? AND trash_unit_id IS NULL`, p.orgID, id).
		Scan(&content, &rev)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, false, nil
	}
	if err != nil {
		return nil, 0, false, err
	}
	return json.RawMessage(content), rev, true, nil
}

func (p kbSQL) KBEnabled(ctx context.Context, workspaceID string) (bool, error) {
	var n int
	err := p.q.QueryRowContext(ctx,
		`SELECT count(*) FROM workspace WHERE org_id = ? AND workspace_id = ? AND kb_enabled = 1 AND trash_unit_id IS NULL`,
		p.orgID, workspaceID).Scan(&n)
	return n > 0, err
}

func (p kbSQL) IDUsed(ctx context.Context, id string) (bool, error) {
	var n int
	err := p.q.QueryRowContext(ctx,
		`SELECT (SELECT count(*) FROM folder WHERE folder_id = ?) + (SELECT count(*) FROM page WHERE page_id = ?)`, id, id).Scan(&n)
	return n > 0, err
}

// maxDepth bounds the ancestor walk, so a corrupt cycle ends.
const maxDepth = 10_000

func (p kbSQL) FolderAncestors(ctx context.Context, id string) ([]string, bool, error) {
	rows, err := p.q.QueryContext(ctx, `
		WITH RECURSIVE up(id, parent, home, depth) AS (
			SELECT folder_id, parent_id, is_home, 0 FROM folder
			 WHERE org_id = ? AND folder_id = ? AND trash_unit_id IS NULL
			UNION ALL
			SELECT f.folder_id, f.parent_id, f.is_home, up.depth + 1 FROM folder f JOIN up ON f.folder_id = up.parent
			 WHERE f.org_id = ? AND f.trash_unit_id IS NULL AND up.depth < ?
		)
		SELECT id, home FROM up ORDER BY depth`, p.orgID, id, p.orgID, maxDepth)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	var chain []string
	home := false
	for rows.Next() {
		var fid string
		var isHome bool
		if err := rows.Scan(&fid, &isHome); err != nil {
			return nil, false, err
		}
		chain = append(chain, fid)
		home = isHome
	}
	return chain, home, rows.Err()
}

// constraintErr maps a unique-index failure to the AD-18 conflict the
// handlers would have returned.
func constraintErr(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	switch {
	case strings.Contains(msg, "UNIQUE constraint failed: folder.parent_id, folder.name_fold"),
		strings.Contains(msg, "UNIQUE constraint failed: page.folder_id, page.name_fold"):
		return pipeline.Errorf(pipeline.CodeConflict, "the name is already used here").WithDetails(map[string]any{"reason": "name_taken"})
	case strings.Contains(msg, "UNIQUE constraint failed: folder.folder_id"),
		strings.Contains(msg, "UNIQUE constraint failed: page.page_id"):
		return pipeline.Errorf(pipeline.CodeConflict, "the id names another item").WithDetails(map[string]any{"reason": "id_taken"})
	}
	return err
}

func (p kbSQL) FolderNameTaken(ctx context.Context, parentID, fold, exceptID string) (bool, error) {
	var n int
	err := p.q.QueryRowContext(ctx,
		`SELECT count(*) FROM folder
		  WHERE org_id = ? AND parent_id = ? AND name_fold = ? AND folder_id <> ? AND trash_unit_id IS NULL`,
		p.orgID, parentID, fold, exceptID).Scan(&n)
	return n > 0, err
}

func (p kbSQL) PageNameTaken(ctx context.Context, folderID, fold, exceptID string) (bool, error) {
	var n int
	err := p.q.QueryRowContext(ctx,
		`SELECT count(*) FROM page
		  WHERE org_id = ? AND folder_id = ? AND name_fold = ? AND page_id <> ? AND trash_unit_id IS NULL`,
		p.orgID, folderID, fold, exceptID).Scan(&n)
	return n > 0, err
}

func (p kbSQL) InsertFolder(ctx context.Context, f kb.Folder, fold string) error {
	var parent any
	if f.ParentID != nil {
		parent = *f.ParentID
	}
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO folder (org_id, folder_id, kb_id, workspace_id, parent_id, name, name_fold, is_home, revision, created_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 0, 0, ?, ?, ?)`,
		p.orgID, f.ID, f.KBID, f.WorkspaceID, parent, f.Name, fold, f.CreatedBy, fmtTime(f.CreatedAt), fmtTime(f.UpdatedAt))
	return constraintErr(err)
}

func (p kbSQL) InsertPage(ctx context.Context, m kb.PageMeta, fold string, content json.RawMessage) error {
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO page (org_id, page_id, workspace_id, folder_id, name, name_fold, revision, content_revision, content, created_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, 0, 0, ?, ?, ?, ?)`,
		p.orgID, m.ID, m.WorkspaceID, m.FolderID, m.Name, fold, string(content), m.CreatedBy, fmtTime(m.CreatedAt), fmtTime(m.UpdatedAt))
	return constraintErr(err)
}

func (p kbSQL) exec(ctx context.Context, query string, args ...any) error {
	res, err := p.q.ExecContext(ctx, query, args...)
	if err != nil {
		return constraintErr(err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("sqlite: kb update changed %d rows", n)
	}
	return nil
}

func (p kbSQL) SetFolderName(ctx context.Context, id, name, fold string) error {
	return p.exec(ctx, `UPDATE folder SET name = ?, name_fold = ? WHERE org_id = ? AND folder_id = ?`, name, fold, p.orgID, id)
}

func (p kbSQL) SetFolderParent(ctx context.Context, id, parentID string) error {
	return p.exec(ctx, `UPDATE folder SET parent_id = ? WHERE org_id = ? AND folder_id = ?`, parentID, p.orgID, id)
}

func (p kbSQL) SetPageName(ctx context.Context, id, name, fold string) error {
	return p.exec(ctx, `UPDATE page SET name = ?, name_fold = ? WHERE org_id = ? AND page_id = ?`, name, fold, p.orgID, id)
}

func (p kbSQL) SetPageFolder(ctx context.Context, id, folderID string) error {
	return p.exec(ctx, `UPDATE page SET folder_id = ? WHERE org_id = ? AND page_id = ?`, folderID, p.orgID, id)
}

func (p kbSQL) SetPageContent(ctx context.Context, id string, content json.RawMessage) error {
	return p.exec(ctx, `UPDATE page SET content = ? WHERE org_id = ? AND page_id = ?`, string(content), p.orgID, id)
}

func (p kbSQL) SetFolderPurpose(ctx context.Context, id, purpose string) error {
	return p.exec(ctx, `UPDATE folder SET purpose = ? WHERE org_id = ? AND folder_id = ?`, nullable(purpose), p.orgID, id)
}

func (p kbSQL) SetPageTemplate(ctx context.Context, id string, on bool) error {
	return p.exec(ctx, `UPDATE page SET is_template = ? WHERE org_id = ? AND page_id = ?`, on, p.orgID, id)
}

func (p kbSQL) SetTag(ctx context.Context, kind, id string, tag kb.Tag) error {
	switch kind {
	case kb.KindFolder:
		return p.exec(ctx, `UPDATE folder SET tag = ? WHERE org_id = ? AND folder_id = ?`, nullable(string(tag)), p.orgID, id)
	case kb.KindPage:
		return p.exec(ctx, `UPDATE page SET tag = ? WHERE org_id = ? AND page_id = ?`, nullable(string(tag)), p.orgID, id)
	}
	return fmt.Errorf("sqlite: no kb item kind %q", kind)
}

// effectiveTag is the nearest tag of a folder or page up its folder chain.
func effectiveTag(ctx context.Context, q Querier, orgID, kind, id string) (kb.Tag, error) {
	folder := id
	if kind == kb.KindPage {
		var own string
		err := q.QueryRowContext(ctx,
			`SELECT COALESCE(tag, ''), folder_id FROM page WHERE org_id = ? AND page_id = ? AND trash_unit_id IS NULL`,
			orgID, id).Scan(&own, &folder)
		if errors.Is(err, sql.ErrNoRows) {
			return kb.TagNone, nil
		}
		if err != nil || own != "" {
			return kb.Tag(own), err
		}
	}
	var tag string
	err := q.QueryRowContext(ctx, `
		WITH RECURSIVE up(id, parent, tag, depth) AS (
			SELECT folder_id, parent_id, tag, 0 FROM folder
			 WHERE org_id = ? AND folder_id = ? AND trash_unit_id IS NULL
			UNION ALL
			SELECT f.folder_id, f.parent_id, f.tag, up.depth + 1 FROM folder f JOIN up ON f.folder_id = up.parent
			 WHERE f.org_id = ? AND f.trash_unit_id IS NULL AND up.tag IS NULL AND up.depth < ?
		)
		SELECT tag FROM up WHERE tag IS NOT NULL ORDER BY depth LIMIT 1`, orgID, folder, orgID, maxDepth).Scan(&tag)
	if errors.Is(err, sql.ErrNoRows) {
		return kb.TagNone, nil
	}
	return kb.Tag(tag), err
}

func (p kbSQL) EffectiveTag(ctx context.Context, kind, id string) (kb.Tag, error) {
	return effectiveTag(ctx, p.q, p.orgID, kind, id)
}

func (p kbSQL) HasNonAIBelow(ctx context.Context, folderID string) (bool, error) {
	// UNION (not UNION ALL) ends a corrupt cycle.
	var found bool
	err := p.q.QueryRowContext(ctx, `
		WITH RECURSIVE down(id) AS (
			VALUES (?)
			UNION
			SELECT f.folder_id FROM folder f JOIN down ON f.parent_id = down.id
			 WHERE f.org_id = ? AND f.trash_unit_id IS NULL
		)
		SELECT EXISTS (SELECT 1 FROM folder f JOIN down ON f.folder_id = down.id
		                WHERE f.org_id = ? AND f.folder_id <> ? AND f.tag = 'non_ai' AND f.trash_unit_id IS NULL)
		    OR EXISTS (SELECT 1 FROM page p JOIN down ON p.folder_id = down.id
		                WHERE p.org_id = ? AND p.tag = 'non_ai' AND p.trash_unit_id IS NULL)`,
		folderID, p.orgID, p.orgID, folderID, p.orgID).Scan(&found)
	return found, err
}

// A unit's rows are exactly what a restore brings back.
func (p kbSQL) TrashedNonAI(ctx context.Context, kind, id string) (bool, error) {
	root := `SELECT trash_unit_id, folder_id FROM page WHERE org_id = ?1 AND page_id = ?2 AND trash_unit_id IS NOT NULL`
	if kind == kb.KindFolder {
		root = `SELECT trash_unit_id, parent_id FROM folder WHERE org_id = ?1 AND folder_id = ?2 AND trash_unit_id IS NOT NULL`
	}
	// The unit's rows have no index. Most calls are about an item that isn't in
	// the trash, such as one being created, and end here.
	var unit string
	var above sql.NullString
	err := p.q.QueryRowContext(ctx, root, p.orgID, id).Scan(&unit, &above)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	var found bool
	err = p.q.QueryRowContext(ctx, `
		WITH RECURSIVE up(id) AS (
			VALUES (?2)
			UNION
			SELECT f.parent_id FROM folder f JOIN up ON f.folder_id = up.id WHERE f.org_id = ?1
		)
		SELECT EXISTS (SELECT 1 FROM folder f JOIN up ON f.folder_id = up.id WHERE f.org_id = ?1 AND f.tag = 'non_ai')
		    OR EXISTS (SELECT 1 FROM folder f WHERE f.org_id = ?1 AND f.trash_unit_id = ?3 AND f.tag = 'non_ai')
		    OR EXISTS (SELECT 1 FROM page p WHERE p.org_id = ?1 AND p.trash_unit_id = ?3 AND p.tag = 'non_ai')`,
		p.orgID, above, unit).Scan(&found)
	return found, err
}

func (p kbSQL) OthersBelow(ctx context.Context, folderID, userID string) (int, error) {
	var n int
	err := p.q.QueryRowContext(ctx, `
		WITH RECURSIVE down(id) AS (
			VALUES (?2)
			UNION
			SELECT f.folder_id FROM folder f JOIN down ON f.parent_id = down.id
			 WHERE f.org_id = ?1 AND f.trash_unit_id IS NULL
		)
		SELECT (SELECT count(*) FROM folder f JOIN down ON f.folder_id = down.id
		         WHERE f.org_id = ?1 AND f.folder_id <> ?2 AND f.created_by <> ?3)
		     + (SELECT count(*) FROM page p JOIN down ON p.folder_id = down.id
		         WHERE p.org_id = ?1 AND p.trash_unit_id IS NULL AND p.created_by <> ?3)`,
		p.orgID, folderID, userID).Scan(&n)
	return n, err
}

func (p kbSQL) IssueIDByKey(ctx context.Context, key string) (string, bool, error) {
	return issueIDByKey(ctx, p.q, p.orgID, key)
}

func (p kbSQL) SectionPageContent(ctx context.Context, pageID string) (json.RawMessage, bool, error) {
	return sectionPageContent(ctx, p.q, p.orgID, pageID)
}

func (p kbSQL) FileOwner(ctx context.Context, fileID string) (string, string, bool, error) {
	return fileOwner(ctx, p.q, p.orgID, fileID)
}

func (p kbSQL) ItemReferences(ctx context.Context, kind, itemID, fileID string) (bool, error) {
	return itemReferences(ctx, p.q, p.orgID, kind, itemID, fileID)
}

func (p kbSQL) FileReferrers(ctx context.Context, fileID string, versions bool) ([]files.Item, error) {
	return fileReferrers(ctx, p.q, p.orgID, fileID, versions)
}

func (p kbSQL) PageIDByPath(ctx context.Context, workspaceID, path string) (string, bool, error) {
	return pageIDByPath(ctx, p.q, p.orgID, workspaceID, path)
}

func (p kbSQL) Bump(ctx context.Context, kind, id string, content bool, at time.Time) error {
	switch kind {
	case kb.KindFolder:
		return p.exec(ctx, `UPDATE folder SET revision = revision + 1, updated_at = ? WHERE org_id = ? AND folder_id = ?`,
			fmtTime(at), p.orgID, id)
	case kb.KindPage:
		inc := 0
		if content {
			inc = 1
		}
		return p.exec(ctx,
			`UPDATE page SET revision = revision + 1, content_revision = content_revision + ?, updated_at = ?
			  WHERE org_id = ? AND page_id = ?`, inc, fmtTime(at), p.orgID, id)
	}
	return fmt.Errorf("sqlite: no kb item kind %q", kind)
}

// ---- read side --------------------------------------------------------------

// KBStore is kb.Store over the file manager.
type KBStore struct{ m *Manager }

// NewKBStore returns the kb module's read-side store.
func NewKBStore(m *Manager) KBStore { return KBStore{m} }

var _ kb.Store = KBStore{}

// readOrg runs fn on a read snapshot of the org file; a missing file is
// (false, nil).
func (s KBStore) readOrg(ctx context.Context, orgID string, fn func(Querier) error) (bool, error) {
	err := s.m.Read(ctx, pipeline.OrgFile(orgID), fn)
	var pe *pipeline.Error
	if errors.As(err, &pe) && pe.Code == pipeline.CodeNotFound {
		return false, nil
	}
	return err == nil, err
}

func (s KBStore) Workspace(ctx context.Context, orgID, workspaceID string) (bool, string, bool, error) {
	var enabled, found bool
	var home string
	_, err := s.readOrg(ctx, orgID, func(q Querier) error {
		err := q.QueryRowContext(ctx, `
			SELECT w.kb_enabled, COALESCE(f.folder_id, '')
			  FROM workspace w
			  LEFT JOIN kb k ON k.workspace_id = w.workspace_id
			  LEFT JOIN folder f ON f.kb_id = k.kb_id AND f.is_home = 1
			 WHERE w.org_id = ? AND w.workspace_id = ? AND w.trash_unit_id IS NULL`, orgID, workspaceID).
			Scan(&enabled, &home)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		found = err == nil
		return err
	})
	return enabled, home, found, err
}

func (s KBStore) Tree(ctx context.Context, orgID, workspaceID string) ([]kb.Folder, []kb.PageMeta, error) {
	var folders []kb.Folder
	var pages []kb.PageMeta
	_, err := s.readOrg(ctx, orgID, func(q Querier) error {
		rows, err := q.QueryContext(ctx,
			`SELECT `+folderCols+` FROM folder
			  WHERE org_id = ? AND workspace_id = ? AND trash_unit_id IS NULL
			  ORDER BY name_fold, folder_id`, orgID, workspaceID)
		if err != nil {
			return err
		}
		for rows.Next() {
			f, err := scanFolder(rows)
			if err != nil {
				rows.Close()
				return err
			}
			folders = append(folders, f)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows, err = q.QueryContext(ctx,
			`SELECT `+pageCols+` FROM page
			  WHERE org_id = ? AND workspace_id = ? AND trash_unit_id IS NULL
			  ORDER BY name_fold, page_id`, orgID, workspaceID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			p, err := scanPageMeta(rows)
			if err != nil {
				return err
			}
			pages = append(pages, p)
		}
		return rows.Err()
	})
	return folders, pages, err
}

func (s KBStore) Page(ctx context.Context, orgID, pageID string) (kb.Page, bool, bool, error) {
	var p kb.Page
	var enabled, found bool
	_, err := s.readOrg(ctx, orgID, func(q Querier) error {
		var content string
		m, err := scanPageMeta(q.QueryRowContext(ctx, `
			SELECT p.page_id, p.workspace_id, p.folder_id, p.name, COALESCE(p.tag, ''), p.is_template, p.revision, p.content_revision,
			       p.created_by, p.created_at, p.updated_at, p.content, w.kb_enabled
			  FROM page p JOIN workspace w ON w.workspace_id = p.workspace_id
			 WHERE p.org_id = ? AND p.page_id = ? AND p.trash_unit_id IS NULL AND w.trash_unit_id IS NULL`, orgID, pageID),
			&content, &enabled)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		p = kb.Page{PageMeta: m, Content: json.RawMessage(content)}
		found = true
		return nil
	})
	return p, enabled, found, err
}

func (s KBStore) Folder(ctx context.Context, orgID, folderID string) (kb.Folder, bool, bool, error) {
	var f kb.Folder
	var enabled, found bool
	_, err := s.readOrg(ctx, orgID, func(q Querier) error {
		p := kbSQL{q: q, orgID: orgID}
		var err error
		if f, found, err = p.Folder(ctx, folderID); err != nil || !found {
			return err
		}
		enabled, err = p.KBEnabled(ctx, f.WorkspaceID)
		return err
	})
	return f, enabled, found, err
}

func (s KBStore) EffectiveTag(ctx context.Context, orgID, kind, id string) (tag kb.Tag, err error) {
	_, err = s.readOrg(ctx, orgID, func(q Querier) error {
		tag, err = effectiveTag(ctx, q, orgID, kind, id)
		return err
	})
	return tag, err
}

func (s KBStore) ChildFolders(ctx context.Context, orgID, folderID, after string, limit int) ([]kb.Folder, error) {
	var out []kb.Folder
	_, err := s.readOrg(ctx, orgID, func(q Querier) error {
		rows, err := q.QueryContext(ctx,
			`SELECT `+folderCols+` FROM folder
			  WHERE org_id = ? AND parent_id = ? AND trash_unit_id IS NULL
			    AND (? = '' OR (name_fold, folder_id) > (SELECT name_fold, folder_id FROM folder WHERE org_id = ? AND folder_id = ?))
			  ORDER BY name_fold, folder_id LIMIT ?`, orgID, folderID, after, orgID, after, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			f, err := scanFolder(rows)
			if err != nil {
				return err
			}
			out = append(out, f)
		}
		return rows.Err()
	})
	return out, err
}

func (s KBStore) ChildPages(ctx context.Context, orgID, folderID, after string, limit int, withContent bool) ([]kb.Page, error) {
	var out []kb.Page
	content := `''`
	if withContent {
		content = `content`
	}
	_, err := s.readOrg(ctx, orgID, func(q Querier) error {
		rows, err := q.QueryContext(ctx,
			`SELECT `+pageCols+`, `+content+` FROM page
			  WHERE org_id = ? AND folder_id = ? AND trash_unit_id IS NULL
			    AND (? = '' OR (name_fold, page_id) > (SELECT name_fold, page_id FROM page WHERE org_id = ? AND page_id = ?))
			  ORDER BY name_fold, page_id LIMIT ?`, orgID, folderID, after, orgID, after, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var tree string
			m, err := scanPageMeta(rows, &tree)
			if err != nil {
				return err
			}
			p := kb.Page{PageMeta: m}
			if withContent {
				p.Content = json.RawMessage(tree)
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}
