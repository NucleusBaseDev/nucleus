package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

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

func scanLink(sc interface{ Scan(...any) error }) (links.Link, error) {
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
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []links.Link
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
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

// liveEnd is the NotTrashed rule for one end of a link, named by its kind
// and id columns.
func liveEnd(kindCol, idCol string) string {
	return `((` + kindCol + ` = 'page' AND EXISTS (SELECT 1 ` + livePageFrom + ` AND p.page_id = ` + idCol + `))
	      OR (` + kindCol + ` = 'issue' AND EXISTS (SELECT 1 ` + liveIssueFrom + ` AND i.issue_id = ` + idCol + `)))`
}

func readGroups(ctx context.Context, q Querier, query string, args ...any) ([]links.Grouped, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []links.Grouped
	for rows.Next() {
		var g links.Grouped
		var at string
		if err := rows.Scan(&g.Kind, &g.ID, &g.BlockID, &at, &g.Content, &g.Explicit, &g.LinkID); err != nil {
			return nil, err
		}
		if g.LinkedAt, err = parseTime(at); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

const groupCols = `MIN(l.created_at), MAX(l.origin = 'content'), MAX(l.origin = 'explicit'),
	COALESCE(MAX(CASE WHEN l.origin = 'explicit' THEN l.link_id END), '')`

func (s LinksStore) Incoming(ctx context.Context, orgID, kind, id string, limit int) (out []links.Grouped, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		out, err = readGroups(ctx, q, `SELECT l.source_kind, l.source_id, '', `+groupCols+` FROM link l
			WHERE l.org_id = ? AND l.target_kind = ? AND l.target_id = ? AND l.source_id <> ?
			  AND l.link_type IS NULL -- typed issue links are read on their own (TypedLinks)
			  AND `+liveEnd("l.source_kind", "l.source_id")+`
			GROUP BY l.source_kind, l.source_id
			ORDER BY MIN(l.created_at) DESC, l.source_id DESC LIMIT ?`,
			orgID, kind, id, id, orgID, orgID, limit)
		return err
	})
	return out, err
}

func (s LinksStore) Outgoing(ctx context.Context, orgID, kind, id string, limit int) (out []links.Grouped, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		out, err = readGroups(ctx, q, `SELECT l.target_kind, l.target_id, COALESCE(l.target_block_id, ''), `+groupCols+` FROM link l
			WHERE l.org_id = ? AND l.source_kind = ? AND l.source_id = ? AND l.target_id <> ?
			  AND l.link_type IS NULL -- typed issue links are read on their own (TypedLinks)
			  AND `+liveEnd("l.target_kind", "l.target_id")+`
			GROUP BY l.target_kind, l.target_id, COALESCE(l.target_block_id, '')
			ORDER BY MIN(l.created_at) DESC, l.target_id DESC LIMIT ?`,
			orgID, kind, id, id, orgID, orgID, limit)
		return err
	})
	return out, err
}

// IssuePageGroups folds section references into their page before applying the
// keyset, so one page cannot straddle pages or be repeated.
func (s LinksStore) IssuePageGroups(ctx context.Context, orgID, issueID string, incoming bool, before time.Time, beforeID string, limit int) (out []links.Grouped, fingerprint string, err error) {
	pageKind, pageID := "l.target_kind", "l.target_id"
	where := "l.source_kind = 'issue' AND l.source_id = ?"
	if incoming {
		pageKind, pageID = "l.source_kind", "l.source_id"
		where = "l.target_kind = 'issue' AND l.target_id = ?"
	}
	base := `SELECT ` + pageKind + `, ` + pageID + `, '', ` + groupCols + ` FROM link l
		WHERE l.org_id = ? AND ` + where + ` AND ` + pageKind + ` = 'page' AND ` + liveEnd(pageKind, pageID) + `
		GROUP BY ` + pageKind + `, ` + pageID
	baseArgs := []any{orgID, issueID, orgID, orgID}
	beforeTime := ""
	if !before.IsZero() {
		beforeTime = fmtTime(before)
	}
	err = s.read(ctx, orgID, func(q Querier) error {
		// One ordered scan supplies both the original fingerprint and the
		// requested keyset page in the same SQLite read snapshot. A changed set
		// invalidates the cursor if a group moves across its boundary.
		rows, readErr := q.QueryContext(ctx, base+` ORDER BY MIN(l.created_at) DESC, `+pageID+` DESC`, baseArgs...)
		if readErr != nil {
			return readErr
		}
		hash := sha256.New()
		buffer := make([]byte, 0, 256)
		for rows.Next() {
			var kind, id, block, at, linkID string
			var content, explicit bool
			if readErr = rows.Scan(&kind, &id, &block, &at, &content, &explicit, &linkID); readErr != nil {
				_ = rows.Close()
				return readErr
			}
			buffer = appendGroupFingerprint(buffer[:0], kind, id, block, at, content, explicit, linkID)
			_, _ = hash.Write(buffer)
			if (limit < 0 || len(out) < limit) && (beforeTime == "" || at < beforeTime || (at == beforeTime && id < beforeID)) {
				linkedAt, parseErr := parseTime(at)
				if parseErr != nil {
					_ = rows.Close()
					return parseErr
				}
				out = append(out, links.Grouped{Kind: kind, ID: id, BlockID: block, LinkedAt: linkedAt, Content: content, Explicit: explicit, LinkID: linkID})
			}
		}
		readErr = rows.Err()
		if closeErr := rows.Close(); readErr == nil {
			readErr = closeErr
		}
		if readErr != nil {
			return readErr
		}
		fingerprint = base64.RawURLEncoding.EncodeToString(hash.Sum(nil)[:16])
		return nil
	})
	return out, fingerprint, err
}

// IndexedIssuePageGroups reads both the ordered page and its invalidation
// token in one SQLite snapshot. The token changes transactionally whenever a
// link or page/workspace liveness can change the grouped result.
func (s LinksStore) IndexedIssuePageGroups(ctx context.Context, orgID, issueID string, incoming bool, before time.Time, beforeID string, limit int) (out []links.Grouped, fingerprint string, err error) {
	err = s.read(ctx, orgID, func(q Querier) error {
		var token []byte
		if err := q.QueryRowContext(ctx, `SELECT token FROM linked_page_epoch WHERE id = 1`).Scan(&token); err != nil {
			return err
		}
		fingerprint = base64.RawURLEncoding.EncodeToString(token)
		query := `SELECT 'page', g.page_id, '', g.linked_at, g.content, g.explicit, g.link_id
			FROM linked_page_group g WHERE g.org_id = ? AND g.issue_id = ? AND g.incoming = ?
			AND EXISTS (SELECT 1 ` + livePageFrom + ` AND p.page_id = g.page_id)`
		args := []any{orgID, issueID, incoming, orgID}
		if !before.IsZero() {
			query += ` AND (g.linked_at, g.page_id) < (?, ?)`
			args = append(args, fmtTime(before), beforeID)
		}
		query += ` ORDER BY g.linked_at DESC, g.page_id DESC LIMIT ?`
		args = append(args, limit)
		out, err = readGroups(ctx, q, query, args...)
		return err
	})
	return out, fingerprint, err
}

// appendGroupFingerprint is byte-for-byte compatible with the original
// fmt.Fprintf(hash, "%q %q %q %q %t %t %q\n", ...) cursor encoding.
func appendGroupFingerprint(dst []byte, kind, id, block, at string, content, explicit bool, linkID string) []byte {
	for _, s := range []string{kind, id, block, at} {
		dst = strconv.AppendQuote(dst, s)
		dst = append(dst, ' ')
	}
	dst = strconv.AppendBool(dst, content)
	dst = append(dst, ' ')
	dst = strconv.AppendBool(dst, explicit)
	dst = append(dst, ' ')
	dst = strconv.AppendQuote(dst, linkID)
	return append(dst, '\n')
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
		rows, err := q.QueryContext(ctx,
			`SELECT p.page_id, p.name, p.workspace_id, p.folder_id, w.name `+livePageFrom+filter+`
			  ORDER BY p.name_fold, p.page_id`, append([]any{orgID}, args...)...)
		if err != nil {
			return err
		}
		wsName := map[string]string{}
		for rows.Next() {
			var ps links.PageSummary
			var ws string
			if err := rows.Scan(&ps.ID, &ps.Name, &ps.WorkspaceID, &ps.FolderID, &ws); err != nil {
				rows.Close()
				return err
			}
			wsName[ps.WorkspaceID] = ws
			out = append(out, ps)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if err := rows.Err(); err != nil || len(out) == 0 {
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
	rows, err := q.QueryContext(ctx,
		`SELECT folder_id, COALESCE(parent_id, ''), name, is_home FROM folder WHERE org_id = ? AND trash_unit_id IS NULL`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := map[string]f{}
	for rows.Next() {
		var id string
		var x f
		if err := rows.Scan(&id, &x.parent, &x.name, &x.home); err != nil {
			return nil, err
		}
		all[id] = x
	}
	if err := rows.Err(); err != nil {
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

func (s LinksStore) Issues(ctx context.Context, orgID string, ids []string) ([]links.IssueSummary, error) {
	var out []links.IssueSummary
	if ids != nil && len(ids) == 0 {
		return out, nil
	}
	filter, args, err := idFilter("i.issue_id", ids)
	if err != nil {
		return nil, err
	}
	err = s.read(ctx, orgID, func(q Querier) error {
		rows, err := q.QueryContext(ctx,
			`SELECT i.issue_id, pr.key_prefix, i.number, i.title, i.project_id, pr.name, s.status_id, s.name, s.category `+
				liveIssueFrom+filter+` ORDER BY pr.key_prefix, i.number`, append([]any{orgID}, args...)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var is links.IssueSummary
			var prefix string
			var number int64
			if err := rows.Scan(&is.ID, &prefix, &number, &is.Title, &is.ProjectID, &is.ProjectName,
				&is.Status.ID, &is.Status.Name, &is.Status.Category); err != nil {
				return err
			}
			is.Key = issues.IssueKey(prefix, number)
			out = append(out, is)
		}
		return rows.Err()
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

func (s LinksStore) Projects(ctx context.Context, orgID string) ([]links.ProjectSummary, error) {
	var out []links.ProjectSummary
	err := s.read(ctx, orgID, func(q Querier) error {
		rows, err := q.QueryContext(ctx,
			`SELECT p.project_id, p.name, p.key_prefix, p.workspace_id FROM project p `+liveProjectJoin+`
			  WHERE p.org_id = ? AND p.trash_unit_id IS NULL ORDER BY p.created_at, p.project_id`, orgID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var p links.ProjectSummary
			if err := rows.Scan(&p.ID, &p.Name, &p.KeyPrefix, &p.WorkspaceID); err != nil {
				return err
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}
