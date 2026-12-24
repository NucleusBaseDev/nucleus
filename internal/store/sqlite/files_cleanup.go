package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/files"
)

// The attachment cleanup job (AD-20, AD-25).

func collectRefs(into map[string]bool, b []byte) {
	if !bytes.Contains(b, []byte("nucleus://file/")) && !bytes.Contains(b, []byte(`"fileId"`)) {
		return
	}
	for _, id := range files.RefIDs(b) {
		into[id] = true
	}
}

// referencedFiles is every file id that page content, issue descriptions
// and comments (trashed ones included: a trash unit can bring them back) or
// a retained version refers to.
func referencedFiles(ctx context.Context, q Querier, orgID string) (map[string]bool, error) {
	refs := map[string]bool{}
	for _, query := range []string{
		`SELECT content FROM page WHERE org_id = ?`,
		`SELECT description FROM issue WHERE org_id = ?`,
		`SELECT body FROM comment WHERE org_id = ?`,
	} {
		if err := eachBlob(ctx, q, query, orgID, func(b []byte) { collectRefs(refs, b) }); err != nil {
			return nil, err
		}
	}
	err := eachBlob(ctx, q, `SELECT snapshot FROM version WHERE org_id = ?`, orgID, func(b []byte) {
		if raw, err := gunzip(b); err == nil {
			collectRefs(refs, raw)
		}
	})
	return refs, err
}

func eachBlob(ctx context.Context, q Querier, query, orgID string, fn func([]byte)) error {
	return eachRow(ctx, q, func(row scanner) error {
		var b []byte
		if err := row.Scan(&b); err != nil {
			return err
		}
		fn(b)
		return nil
	}, query, orgID)
}

// CleanupFiles runs the attachment cleanup in every org file, each under
// its writer lock: a file row no content, version or comment refers to is
// marked unreferenced (and unmarked once one does again); a row
// unreferenced for longer than grace is deleted, and then its blob when no
// row names it; blobs and temporary files no row names and older than grace
// are deleted too. It returns how many rows and blobs it deleted, and is
// idempotent.
func (m *Manager) CleanupFiles(ctx context.Context, now time.Time, grace time.Duration) (int64, error) {
	return m.eachOrgWrite(ctx, func(q Querier, orgID string) (int64, error) {
		return m.cleanupOrgFiles(ctx, q, orgID, now.UTC(), grace)
	})
}

type fileRow struct {
	id, sha string
	since   sql.NullString
}

func scanFileRow(row scanner) (fileRow, error) {
	var r fileRow
	err := row.Scan(&r.id, &r.sha, &r.since)
	return r, err
}

func (m *Manager) cleanupOrgFiles(ctx context.Context, q Querier, orgID string, now time.Time, grace time.Duration) (int64, error) {
	cutoff := now.Add(-grace)
	deleted, gone, err := cleanupFileRows(ctx, q, orgID, now, cutoff)
	if err != nil {
		return 0, err
	}
	named := map[string]bool{}
	if err := eachBlob(ctx, q, `SELECT DISTINCT sha256 FROM file WHERE org_id = ?`, orgID, func(b []byte) { named[string(b)] = true }); err != nil {
		return 0, err
	}
	dir := m.filesDir(orgID)
	for sha := range gone {
		if named[sha] {
			continue
		}
		if err := os.Remove(filepath.Join(dir, sha)); err == nil {
			deleted++
		} else if !errors.Is(err, os.ErrNotExist) {
			return deleted, err
		}
	}
	n, err := removeStrayBlobs(dir, named, cutoff)
	return deleted + n, err
}

// cleanupFileRows marks, unmarks and deletes an org's file rows. It returns
// how many it deleted and the blobs those rows named.
func cleanupFileRows(ctx context.Context, q Querier, orgID string, now, cutoff time.Time) (int64, map[string]bool, error) {
	list, err := queryRows(ctx, q, scanFileRow, `SELECT file_id, sha256, unreferenced_since FROM file WHERE org_id = ?`, orgID)
	if err != nil || len(list) == 0 {
		return 0, nil, err
	}
	refs, err := referencedFiles(ctx, q, orgID)
	if err != nil {
		return 0, nil, err
	}
	var deleted int64
	gone := map[string]bool{}
	for _, r := range list {
		switch {
		case refs[r.id]:
			if r.since.Valid {
				if _, err := q.ExecContext(ctx, `UPDATE file SET unreferenced_since = NULL WHERE org_id = ? AND file_id = ?`, orgID, r.id); err != nil {
					return 0, nil, err
				}
			}
		case !r.since.Valid:
			if _, err := q.ExecContext(ctx, `UPDATE file SET unreferenced_since = ? WHERE org_id = ? AND file_id = ?`, fmtTime(now), orgID, r.id); err != nil {
				return 0, nil, err
			}
		default:
			since, err := parseTime(r.since.String)
			if err != nil || since.After(cutoff) {
				continue
			}
			if _, err := q.ExecContext(ctx, `DELETE FROM file WHERE org_id = ? AND file_id = ?`, orgID, r.id); err != nil {
				return 0, nil, err
			}
			deleted++
			gone[r.sha] = true
		}
	}
	return deleted, gone, nil
}

// removeStrayBlobs deletes the blobs no row names (an upload whose row never
// committed) and the abandoned temporary files that are older than cutoff.
func removeStrayBlobs(dir string, named map[string]bool, cutoff time.Time) (int64, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	var deleted int64
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || named[name] || (!shaPattern.MatchString(name) && !strings.HasPrefix(name, tmpPrefix)) {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err == nil {
			deleted++
		} else if !errors.Is(err, os.ErrNotExist) {
			return deleted, fmt.Errorf("remove %s: %w", name, err)
		}
	}
	return deleted, nil
}
