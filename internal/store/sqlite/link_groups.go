package sqlite

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/links"
)

// Links grouped by the item at their other end, and the cursors of a paged
// list of them.

// liveEnd is the NotTrashed rule for one end of a link, named by its kind
// and id columns.
func liveEnd(kindCol, idCol string) string {
	return `((` + kindCol + ` = 'page' AND EXISTS (SELECT 1 ` + livePageFrom + ` AND p.page_id = ` + idCol + `))
	      OR (` + kindCol + ` = 'issue' AND EXISTS (SELECT 1 ` + liveIssueFrom + ` AND i.issue_id = ` + idCol + `)))`
}

func scanGroup(row scanner) (links.Grouped, error) {
	var g links.Grouped
	var at string
	if err := row.Scan(&g.Kind, &g.ID, &g.BlockID, &at, &g.Content, &g.Explicit, &g.LinkID); err != nil {
		return g, err
	}
	var err error
	g.LinkedAt, err = parseTime(at)
	return g, err
}

func readGroups(ctx context.Context, q Querier, query string, args ...any) ([]links.Grouped, error) {
	return queryRows(ctx, q, scanGroup, query, args...)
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
		hash := sha256.New()
		buffer := make([]byte, 0, 256)
		err := eachRow(ctx, q, func(row scanner) error {
			var kind, id, block, at, linkID string
			var content, explicit bool
			if err := row.Scan(&kind, &id, &block, &at, &content, &explicit, &linkID); err != nil {
				return err
			}
			buffer = appendGroupFingerprint(buffer[:0], kind, id, block, at, content, explicit, linkID)
			_, _ = hash.Write(buffer)
			if (limit < 0 || len(out) < limit) && (beforeTime == "" || at < beforeTime || (at == beforeTime && id < beforeID)) {
				linkedAt, err := parseTime(at)
				if err != nil {
					return err
				}
				out = append(out, links.Grouped{Kind: kind, ID: id, BlockID: block, LinkedAt: linkedAt, Content: content, Explicit: explicit, LinkID: linkID})
			}
			return nil
		}, base+` ORDER BY MIN(l.created_at) DESC, `+pageID+` DESC`, baseArgs...)
		if err != nil {
			return err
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
