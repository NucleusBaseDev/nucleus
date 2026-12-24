package sqlite

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"

	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Which pages and issues refer to a file: in their content, their live
// comments or their retained versions.

// fileMarks are how stored JSON refers to a file: an image's src and an
// attachment's fileId attribute.
func fileMarks(id string) [2]string {
	return [2]string{files.RefPrefix + id, `"fileId":"` + id + `"`}
}

func mentions(b []byte, id string) bool {
	for _, m := range fileMarks(id) {
		if bytes.Contains(b, []byte(m)) {
			return true
		}
	}
	return false
}

// References checks the item's current content (and, for an issue, its
// live comments) with instr, then its retained versions, whose snapshots
// are compressed.
func (s FilesStore) References(ctx context.Context, orgID, kind, itemID, fileID string) (bool, error) {
	var found bool
	err := s.m.Read(ctx, pipeline.OrgFile(orgID), func(q Querier) error {
		var err error
		found, err = itemReferences(ctx, q, orgID, kind, itemID, fileID)
		return err
	})
	return found, err
}

// itemReferences is References on q: what Reader and the write-time check
// (files.RefPort) count as the item referring to the file.
func itemReferences(ctx context.Context, q Querier, orgID, kind, itemID, fileID string) (bool, error) {
	marks := fileMarks(fileID)
	var query string
	switch kind {
	case files.KindPage:
		query = `SELECT count(*) FROM page WHERE org_id = ?1 AND page_id = ?2 AND (instr(content, ?3) > 0 OR instr(content, ?4) > 0)`
	case files.KindIssue:
		query = `SELECT (SELECT count(*) FROM issue WHERE org_id = ?1 AND issue_id = ?2
		                  AND (instr(description, ?3) > 0 OR instr(description, ?4) > 0))
		              + (SELECT count(*) FROM comment WHERE org_id = ?1 AND issue_id = ?2 AND trash_unit_id IS NULL
		                  AND (instr(body, ?3) > 0 OR instr(body, ?4) > 0))`
	default:
		return false, nil
	}
	var n int
	if err := q.QueryRowContext(ctx, query, orgID, itemID, marks[0], marks[1]).Scan(&n); err != nil {
		return false, err
	}
	if n > 0 {
		return true, nil
	}
	found := false
	err := eachRow(ctx, q, func(row scanner) error {
		var blob []byte
		if err := row.Scan(&blob); err != nil {
			return err
		}
		if raw, err := gunzip(blob); err == nil && mentions(raw, fileID) {
			found = true
			return errStopRows
		}
		return nil
	}, `SELECT snapshot FROM version WHERE org_id = ? AND item_kind = ? AND item_id = ?`, orgID, kind, itemID)
	return found, err
}

func scanFileItem(row scanner) (files.Item, error) {
	var it files.Item
	err := row.Scan(&it.Kind, &it.ID)
	return it, err
}

// fileReferrers lists the live pages and issues whose current content or
// live comments refer to the file (files.RefPort); with versions, the live
// ones whose retained versions do.
func fileReferrers(ctx context.Context, q Querier, orgID, fileID string, versions bool) ([]files.Item, error) {
	marks := fileMarks(fileID)
	if !versions {
		return queryRows(ctx, q, scanFileItem, `
			SELECT 'page', p.page_id `+livePageFrom+` AND (instr(p.content, ?) > 0 OR instr(p.content, ?) > 0)
			UNION
			SELECT 'issue', i.issue_id `+liveIssueFrom+` AND (instr(i.description, ?) > 0 OR instr(i.description, ?) > 0
			    OR EXISTS (SELECT 1 FROM comment c WHERE c.org_id = i.org_id AND c.issue_id = i.issue_id
			               AND c.trash_unit_id IS NULL AND (instr(c.body, ?) > 0 OR instr(c.body, ?) > 0)))`,
			orgID, marks[0], marks[1], orgID, marks[0], marks[1], marks[0], marks[1])
	}
	var found []files.Item
	err := eachRow(ctx, q, func(row scanner) error {
		var it files.Item
		var blob []byte
		if err := row.Scan(&it.Kind, &it.ID, &blob); err != nil {
			return err
		}
		if n := len(found); n > 0 && found[n-1] == it {
			return nil
		}
		if raw, err := gunzip(blob); err == nil && mentions(raw, fileID) {
			found = append(found, it)
		}
		return nil
	}, `SELECT item_kind, item_id, snapshot FROM version WHERE org_id = ? ORDER BY item_kind, item_id`, orgID)
	if err != nil {
		return nil, err
	}
	var out []files.Item
	for _, it := range found {
		live, err := itemLive(ctx, q, orgID, it.Kind, it.ID)
		if err != nil {
			return nil, err
		}
		if live {
			out = append(out, it)
		}
	}
	return out, nil
}

// gunzip is a version snapshot's JSON (history encodes them gzipped).
func gunzip(b []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(r, 64<<20))
}
