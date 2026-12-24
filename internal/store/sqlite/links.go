package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	msqlite "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Ports of internal/links: the write port on one org file and the read-side
// Store. Summaries list only live items: not trashed, under live containers,
// and pages only in an enabled KB (the NotTrashed rule, AD-28).

func init() {
	RegisterPort(links.PortLinks, func(q Querier, f pipeline.FileRef, _ *Manager) any {
		return linksSQL{q: q, orgID: f.OrgID}
	})
}

type linksSQL struct {
	q     Querier
	orgID string
}

var _ links.Port = linksSQL{}

const linkCols = `link_id, origin, source_kind, source_id, COALESCE(source_block_id, ''), target_kind, target_id,
	COALESCE(target_block_id, ''), COALESCE(link_type, ''), created_by, created_at`

// contentLinkCols is linkCols for content links, which never have a type:
// it also reads a file older than link_type (the backfill of migration 5).
const contentLinkCols = `link_id, origin, source_kind, source_id, COALESCE(source_block_id, ''), target_kind, target_id,
	COALESCE(target_block_id, ''), '', created_by, created_at`

func scanLink(sc scanner) (links.Link, error) {
	var l links.Link
	var created string
	if err := sc.Scan(&l.ID, &l.Origin, &l.SourceKind, &l.SourceID, &l.SourceBlockID, &l.TargetKind, &l.TargetID,
		&l.TargetBlockID, &l.LinkType, &l.CreatedBy, &created); err != nil {
		return l, err
	}
	var err error
	l.CreatedAt, err = parseTime(created)
	return l, err
}

func readLinks(ctx context.Context, q Querier, query string, args ...any) ([]links.Link, error) {
	return queryRows(ctx, q, scanLink, query, args...)
}

func readLink(ctx context.Context, q Querier, where string, args ...any) (links.Link, bool, error) {
	l, err := scanLink(q.QueryRowContext(ctx, `SELECT `+linkCols+` FROM link WHERE `+where, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return links.Link{}, false, nil
	}
	return l, err == nil, err
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (p linksSQL) ContentLinks(ctx context.Context, sourceKind, sourceID string) ([]links.Link, error) {
	return readLinks(ctx, p.q, `SELECT `+contentLinkCols+` FROM link
		WHERE org_id = ? AND origin = 'content' AND source_kind = ? AND source_id = ?`, p.orgID, sourceKind, sourceID)
}

func (p linksSQL) DeleteLinks(ctx context.Context, ids []string) error {
	b, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	_, err = p.q.ExecContext(ctx, `DELETE FROM link WHERE org_id = ? AND link_id IN (SELECT value FROM json_each(?))`, p.orgID, string(b))
	return err
}

func (p linksSQL) PageContent(ctx context.Context, pageID string) (json.RawMessage, bool, error) {
	var content string
	err := p.q.QueryRowContext(ctx, `SELECT content FROM page WHERE org_id = ? AND page_id = ?`, p.orgID, pageID).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return json.RawMessage(content), err == nil, err
}

func (p linksSQL) InsertLink(ctx context.Context, l links.Link) error {
	// Only a typed link names link_type, so the migration-5 backfill still
	// inserts into a file older than the column.
	cols, marks := `created_by, created_at`, `?, ?`
	args := []any{p.orgID, l.ID, l.Origin, l.SourceKind, l.SourceID, nullable(l.SourceBlockID), l.TargetKind, l.TargetID,
		nullable(l.TargetBlockID), l.CreatedBy, fmtTime(l.CreatedAt)}
	if l.LinkType != "" {
		cols, marks = cols+`, link_type`, marks+`, ?`
		args = append(args, l.LinkType)
	}
	_, err := p.q.ExecContext(ctx,
		`INSERT INTO link (org_id, link_id, origin, source_kind, source_id, source_block_id, target_kind, target_id,
		                   target_block_id, `+cols+`)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, `+marks+`)`, args...)
	var se *msqlite.Error
	if err == nil || !errors.As(err, &se) ||
		(se.Code() != sqlite3.SQLITE_CONSTRAINT_UNIQUE && se.Code() != sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY) {
		return err
	}
	// The primary key is the link id; the unique index is the link itself.
	reason := "link_taken"
	if se.Code() == sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY {
		reason = "id_taken"
	}
	return pipeline.Errorf(pipeline.CodeConflict, "the link already exists").WithDetails(map[string]any{"reason": reason})
}

func (p linksSQL) ItemExists(ctx context.Context, kind, id string) (bool, error) {
	var q string
	switch kind {
	case links.KindPage:
		q = `SELECT count(*) FROM page WHERE org_id = ? AND page_id = ?`
	case links.KindIssue:
		q = `SELECT count(*) FROM issue WHERE org_id = ? AND issue_id = ?`
	default:
		return false, nil
	}
	var n int
	err := p.q.QueryRowContext(ctx, q, p.orgID, id).Scan(&n)
	return n > 0, err
}

// livePageWhere and liveIssueFrom are the NotTrashed rule for link ends.
const (
	livePageFrom = `FROM page p JOIN workspace w ON w.workspace_id = p.workspace_id
		WHERE p.org_id = ? AND p.trash_unit_id IS NULL AND w.trash_unit_id IS NULL AND w.kb_enabled = 1`
	liveIssueFrom = `FROM issue i
		JOIN project pr ON pr.project_id = i.project_id AND pr.trash_unit_id IS NULL
		JOIN workspace w ON w.workspace_id = pr.workspace_id AND w.trash_unit_id IS NULL
		JOIN status s ON s.status_id = i.status_id
		WHERE i.org_id = ? AND i.trash_unit_id IS NULL`
)

func (p linksSQL) ItemLive(ctx context.Context, kind, id string) (bool, error) {
	var q string
	switch kind {
	case links.KindPage:
		q = `SELECT count(*) ` + livePageFrom + ` AND p.page_id = ?`
	case links.KindIssue:
		q = `SELECT count(*) ` + liveIssueFrom + ` AND i.issue_id = ?`
	default:
		return false, nil
	}
	var n int
	err := p.q.QueryRowContext(ctx, q, p.orgID, id).Scan(&n)
	return n > 0, err
}

func (p linksSQL) Explicit(ctx context.Context, issueID, pageID string) (links.Link, bool, error) {
	return readLink(ctx, p.q, `org_id = ? AND origin = 'explicit' AND source_kind = 'issue' AND source_id = ?
		AND target_kind = 'page' AND target_id = ?`, p.orgID, issueID, pageID)
}

func (p linksSQL) TypedLink(ctx context.Context, sourceID, targetID, linkType string) (links.Link, bool, error) {
	return readLink(ctx, p.q, `org_id = ? AND origin = 'explicit' AND source_kind = 'issue' AND source_id = ?
		AND target_kind = 'issue' AND target_id = ? AND link_type = ?`, p.orgID, sourceID, targetID, linkType)
}

func (p linksSQL) LinkByID(ctx context.Context, id string) (links.Link, bool, error) {
	return readLink(ctx, p.q, `link_id = ?`, id)
}

func (p linksSQL) DeleteExplicit(ctx context.Context, issueID, pageID string) (links.Link, bool, error) {
	l, ok, err := p.Explicit(ctx, issueID, pageID)
	if err != nil || !ok {
		return l, ok, err
	}
	res, err := p.q.ExecContext(ctx, `DELETE FROM link WHERE org_id = ? AND link_id = ?`, p.orgID, l.ID)
	if err != nil {
		return l, false, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return l, false, err
	} else if n != 1 {
		return l, false, fmt.Errorf("sqlite: unlink removed %d rows", n)
	}
	return l, true, nil
}

// ---- read side --------------------------------------------------------------

// LinksStore is links.Store over the file manager.
type LinksStore struct{ m *Manager }

// NewLinksStore returns the links module's read-side store.
func NewLinksStore(m *Manager) LinksStore { return LinksStore{m} }

var _ links.Store = LinksStore{}

// read runs fn on a read snapshot of the org file; a missing file reads as
// empty.
func (s LinksStore) read(ctx context.Context, orgID string, fn func(Querier) error) error {
	err := s.m.Read(ctx, pipeline.OrgFile(orgID), fn)
	var pe *pipeline.Error
	if errors.As(err, &pe) && pe.Code == pipeline.CodeNotFound {
		return nil
	}
	return err
}

func (s LinksStore) OrgExists(ctx context.Context, orgID string) (bool, error) {
	var n int
	err := s.read(ctx, orgID, func(q Querier) error {
		return q.QueryRowContext(ctx, `SELECT count(*) FROM org WHERE org_id = ?`, orgID).Scan(&n)
	})
	return n > 0, err
}

// idFilter restricts a query to the ids in a JSON array; nil ids means all.
func idFilter(col string, ids []string) (string, []any, error) {
	if ids == nil {
		return "", nil, nil
	}
	b, err := json.Marshal(ids)
	if err != nil {
		return "", nil, err
	}
	return ` AND ` + col + ` IN (SELECT value FROM json_each(?))`, []any{string(b)}, nil
}

func (s LinksStore) Pages(ctx context.Context, orgID string, ids []string) ([]links.PageSummary, error) {
	var out []links.PageSummary
	if ids != nil && len(ids) == 0 {
		return out, nil
	}
	filter, args, err := idFilter("p.page_id", ids)
	if err != nil {
		return nil, err
	}
	err = s.read(ctx, orgID, func(q Querier) error {
		wsName := map[string]string{}
		err := eachRow(ctx, q, func(row scanner) error {
			var ps links.PageSummary
			var ws string
			if err := row.Scan(&ps.ID, &ps.Name, &ps.WorkspaceID, &ps.FolderID, &ws); err != nil {
				return err
			}
			wsName[ps.WorkspaceID] = ws
			out = append(out, ps)
			return nil
		}, `SELECT p.page_id, p.name, p.workspace_id, p.folder_id, w.name `+livePageFrom+filter+`
			  ORDER BY p.name_fold, p.page_id`, append([]any{orgID}, args...)...)
		if err != nil || len(out) == 0 {
			return err
		}
		paths, err := folderPaths(ctx, q, orgID)
		if err != nil {
			return err
		}
		for i := range out {
			parts := append([]string{wsName[out[i].WorkspaceID]}, paths(out[i].FolderID)...)
			out[i].Path = strings.Join(parts, " / ")
		}
		return nil
	})
	return out, err
}

// folderPaths reads the org's live folders once and returns a function
// giving a folder's names from Home (excluded) down to it.
func folderPaths(ctx context.Context, q Querier, orgID string) (func(string) []string, error) {
	type f struct {
		parent string
		name   string
		home   bool
	}
	all := map[string]f{}
	err := eachRow(ctx, q, func(row scanner) error {
		var id string
		var x f
		if err := row.Scan(&id, &x.parent, &x.name, &x.home); err != nil {
			return err
		}
		all[id] = x
		return nil
	}, `SELECT folder_id, COALESCE(parent_id, ''), name, is_home FROM folder WHERE org_id = ? AND trash_unit_id IS NULL`, orgID)
	if err != nil {
		return nil, err
	}
	memo := map[string][]string{}
	return func(start string) []string {
		if p, ok := memo[start]; ok {
			return p
		}
		var names []string
		seen := map[string]bool{}
		for id := start; !seen[id]; {
			cur, ok := all[id]
			if !ok || cur.home {
				break
			}
			seen[id] = true
			names = append([]string{cur.name}, names...)
			id = cur.parent
		}
		memo[start] = names
		return names
	}, nil
}

func scanLinkedIssue(row scanner) (links.IssueSummary, error) {
	var is links.IssueSummary
	var prefix string
	var number int64
	if err := row.Scan(&is.ID, &prefix, &number, &is.Title, &is.ProjectID, &is.ProjectName,
		&is.Status.ID, &is.Status.Name, &is.Status.Category); err != nil {
		return is, err
	}
	is.Key = issues.IssueKey(prefix, number)
	return is, nil
}

func (s LinksStore) Issues(ctx context.Context, orgID string, ids []string) ([]links.IssueSummary, error) {
	var out []links.IssueSummary
	if ids != nil && len(ids) == 0 {
		return out, nil
	}
	filter, args, err := idFilter("i.issue_id", ids)
	if err != nil {
		return nil, err
	}
	err = s.read(ctx, orgID, func(q Querier) (err error) {
		out, err = queryRows(ctx, q, scanLinkedIssue,
			`SELECT i.issue_id, pr.key_prefix, i.number, i.title, i.project_id, pr.name, s.status_id, s.name, s.category `+
				liveIssueFrom+filter+` ORDER BY pr.key_prefix, i.number`, append([]any{orgID}, args...)...)
		return err
	})
	return out, err
}

func (s LinksStore) TypedLinks(ctx context.Context, orgID, issueID string, limit int) (out []links.Link, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		out, err = readLinks(ctx, q, `SELECT `+linkCols+` FROM link l
			WHERE l.org_id = ? AND l.link_type IS NOT NULL AND l.source_kind = 'issue' AND l.target_kind = 'issue'
			  AND ((l.source_id = ? AND EXISTS (SELECT 1 `+liveIssueFrom+` AND i.issue_id = l.target_id))
			    OR (l.target_id = ? AND EXISTS (SELECT 1 `+liveIssueFrom+` AND i.issue_id = l.source_id)))
			ORDER BY l.created_at, l.link_id LIMIT ?`, orgID, issueID, orgID, issueID, orgID, limit)
		return err
	})
	return out, err
}

func scanLinkedProject(row scanner) (links.ProjectSummary, error) {
	var p links.ProjectSummary
	err := row.Scan(&p.ID, &p.Name, &p.KeyPrefix, &p.WorkspaceID)
	return p, err
}

func (s LinksStore) Projects(ctx context.Context, orgID string) ([]links.ProjectSummary, error) {
	var out []links.ProjectSummary
	err := s.read(ctx, orgID, func(q Querier) (err error) {
		out, err = queryRows(ctx, q, scanLinkedProject,
			`SELECT p.project_id, p.name, p.key_prefix, p.workspace_id FROM project p `+liveProjectJoin+`
			  WHERE p.org_id = ? AND p.trash_unit_id IS NULL ORDER BY p.created_at, p.project_id`, orgID)
		return err
	})
	return out, err
}
