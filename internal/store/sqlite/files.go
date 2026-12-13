package sqlite

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Ports of internal/files (AD-20): the write port on one org file, the
// read-side Store and BlobStore, and the cleanup job's direct writes
// (AD-25). Blobs live in data/orgs/<org_id>/files/<sha256>.

func init() {
	RegisterPort(files.PortFiles, func(q Querier, f pipeline.FileRef, m *Manager) any {
		return filesSQL{q: q, orgID: f.OrgID, m: m}
	})
}

// shaPattern is a blob's name: a lowercase hex SHA-256.
var shaPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// tmpPrefix starts the name of a blob still being written.
const tmpPrefix = ".tmp-"

// filesDir is an org's blob folder.
func (m *Manager) filesDir(orgID string) string { return filepath.Join(m.dir, "orgs", orgID, "files") }

func (m *Manager) blobPath(orgID, sha string) (string, error) {
	if !orgIDPattern.MatchString(orgID) || !shaPattern.MatchString(sha) {
		return "", pipeline.Errorf(pipeline.CodeNotFound, "file not found")
	}
	return filepath.Join(m.filesDir(orgID), sha), nil
}

const fileCols = `file_id, org_id, sha256, name, content_type, size, item_kind, item_id, created_by, created_at`

func scanFile(sc interface{ Scan(...any) error }) (files.File, error) {
	var f files.File
	var created string
	if err := sc.Scan(&f.ID, &f.OrgID, &f.SHA256, &f.Name, &f.ContentType, &f.Size, &f.ItemKind, &f.ItemID, &f.CreatedBy, &created); err != nil {
		return f, err
	}
	var err error
	f.CreatedAt, err = parseTime(created)
	return f, err
}

func readFile(ctx context.Context, q Querier, orgID, id string) (files.File, bool, error) {
	f, err := scanFile(q.QueryRowContext(ctx, `SELECT `+fileCols+` FROM file WHERE org_id = ? AND file_id = ?`, orgID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return files.File{}, false, nil
	}
	return f, err == nil, err
}

// fileOwner is the page or issue a file was uploaded into, for the
// Markdown converters' file resolvers (kb and issues ports).
func fileOwner(ctx context.Context, q Querier, orgID, id string) (kind, itemID string, ok bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT item_kind, item_id FROM file WHERE org_id = ? AND file_id = ?`, orgID, id).Scan(&kind, &itemID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	return kind, itemID, err == nil, err
}

func itemLive(ctx context.Context, q Querier, orgID, kind, id string) (bool, error) {
	var query string
	switch kind {
	case files.KindPage:
		query = `SELECT count(*) ` + livePageFrom + ` AND p.page_id = ?`
	case files.KindIssue:
		query = `SELECT count(*) ` + liveIssueFrom + ` AND i.issue_id = ?`
	default:
		return false, nil
	}
	var n int
	err := q.QueryRowContext(ctx, query, orgID, id).Scan(&n)
	return n > 0, err
}

// ---- write port ---------------------------------------------------------------

type filesSQL struct {
	q     Querier
	orgID string
	m     *Manager
}

var _ files.Port = filesSQL{}

func (p filesSQL) ItemState(ctx context.Context, kind, id string) (exists, live bool, err error) {
	var n int
	switch kind {
	case files.KindPage:
		err = p.q.QueryRowContext(ctx, `SELECT count(*) FROM page WHERE org_id = ? AND page_id = ?`, p.orgID, id).Scan(&n)
	case files.KindIssue:
		err = p.q.QueryRowContext(ctx, `SELECT count(*) FROM issue WHERE org_id = ? AND issue_id = ?`, p.orgID, id).Scan(&n)
	}
	if err != nil || n == 0 {
		return false, false, err
	}
	live, err = itemLive(ctx, p.q, p.orgID, kind, id)
	return true, live, err
}

func (p filesSQL) BlobExists(_ context.Context, sha string) (bool, error) {
	path, err := p.m.blobPath(p.orgID, sha)
	if err != nil {
		return false, nil
	}
	st, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil && st.Mode().IsRegular(), err
}

func (p filesSQL) FileOwner(ctx context.Context, fileID string) (string, string, bool, error) {
	return fileOwner(ctx, p.q, p.orgID, fileID)
}

func (p filesSQL) ItemReferences(ctx context.Context, kind, itemID, fileID string) (bool, error) {
	return itemReferences(ctx, p.q, p.orgID, kind, itemID, fileID)
}

func (p filesSQL) FileReferrers(ctx context.Context, fileID string, versions bool) ([]files.Item, error) {
	return fileReferrers(ctx, p.q, p.orgID, fileID, versions)
}

func (p filesSQL) File(ctx context.Context, id string) (files.File, bool, error) {
	return readFile(ctx, p.q, p.orgID, id)
}

func (p filesSQL) InsertFile(ctx context.Context, f files.File) error {
	_, err := p.q.ExecContext(ctx, `INSERT INTO file (`+fileCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		f.ID, p.orgID, f.SHA256, f.Name, f.ContentType, f.Size, f.ItemKind, f.ItemID, f.CreatedBy, fmtTime(f.CreatedAt))
	return err
}

// ---- read side ------------------------------------------------------------------

// FilesStore is the files module's read-side Store and its BlobStore.
type FilesStore struct{ m *Manager }

// NewFilesStore returns the files module's store.
func NewFilesStore(m *Manager) FilesStore { return FilesStore{m} }

var (
	_ files.Store     = FilesStore{}
	_ files.BlobStore = FilesStore{}
)

func (s FilesStore) ItemLive(ctx context.Context, orgID, kind, id string) (bool, error) {
	var live bool
	err := s.m.Read(ctx, pipeline.OrgFile(orgID), func(q Querier) error {
		var err error
		live, err = itemLive(ctx, q, orgID, kind, id)
		return err
	})
	return live, err
}

func (s FilesStore) File(ctx context.Context, orgID, id string) (files.File, bool, error) {
	var (
		f     files.File
		found bool
	)
	err := s.m.Read(ctx, pipeline.OrgFile(orgID), func(q Querier) error {
		var err error
		f, found, err = readFile(ctx, q, orgID, id)
		return err
	})
	return f, found, err
}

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
	rows, err := q.QueryContext(ctx, `SELECT snapshot FROM version WHERE org_id = ? AND item_kind = ? AND item_id = ?`, orgID, kind, itemID)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var blob []byte
		if err := rows.Scan(&blob); err != nil {
			return false, err
		}
		raw, err := gunzip(blob)
		if err != nil {
			continue
		}
		if mentions(raw, fileID) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// fileReferrers lists the live pages and issues whose current content or
// live comments refer to the file (files.RefPort); with versions, the live
// ones whose retained versions do.
func fileReferrers(ctx context.Context, q Querier, orgID, fileID string, versions bool) ([]files.Item, error) {
	marks := fileMarks(fileID)
	var out []files.Item
	if !versions {
		rows, err := q.QueryContext(ctx, `
			SELECT 'page', p.page_id `+livePageFrom+` AND (instr(p.content, ?) > 0 OR instr(p.content, ?) > 0)
			UNION
			SELECT 'issue', i.issue_id `+liveIssueFrom+` AND (instr(i.description, ?) > 0 OR instr(i.description, ?) > 0
			    OR EXISTS (SELECT 1 FROM comment c WHERE c.org_id = i.org_id AND c.issue_id = i.issue_id
			               AND c.trash_unit_id IS NULL AND (instr(c.body, ?) > 0 OR instr(c.body, ?) > 0)))`,
			orgID, marks[0], marks[1], orgID, marks[0], marks[1], marks[0], marks[1])
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var it files.Item
			if err := rows.Scan(&it.Kind, &it.ID); err != nil {
				return nil, err
			}
			out = append(out, it)
		}
		return out, rows.Err()
	}
	rows, err := q.QueryContext(ctx, `SELECT item_kind, item_id, snapshot FROM version WHERE org_id = ? ORDER BY item_kind, item_id`, orgID)
	if err != nil {
		return nil, err
	}
	var found []files.Item
	for rows.Next() {
		var it files.Item
		var blob []byte
		if err := rows.Scan(&it.Kind, &it.ID, &blob); err != nil {
			rows.Close()
			return nil, err
		}
		if n := len(found); n > 0 && found[n-1] == it {
			continue
		}
		if raw, err := gunzip(blob); err == nil && mentions(raw, fileID) {
			found = append(found, it)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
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

// blob is an open blob file.
type blob struct {
	*os.File
	mod time.Time
}

func (b blob) ModTime() time.Time { return b.mod }

func (s FilesStore) OpenBlob(_ context.Context, orgID, sha string) (files.Blob, error) {
	path, err := s.m.blobPath(orgID, sha)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, pipeline.Errorf(pipeline.CodeNotFound, "file not found")
	}
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		if err == nil {
			err = pipeline.Errorf(pipeline.CodeNotFound, "file not found")
		}
		return nil, err
	}
	return blob{File: f, mod: st.ModTime()}, nil
}

// PutBlob writes r to a temporary file in the org's files/ folder, hashing
// it and refusing it past limit bytes, then fsyncs it, renames it to its
// sha256 (replacing an identical blob, so a fresh upload always has a
// fresh modification time) and fsyncs the folder (AD-20).
func (s FilesStore) PutBlob(ctx context.Context, orgID string, r io.Reader, limit int64) (string, int64, error) {
	if !orgIDPattern.MatchString(orgID) {
		return "", 0, pipeline.Errorf(pipeline.CodeNotFound, "organization not found")
	}
	if _, err := os.Stat(s.m.orgPath(orgID)); errors.Is(err, os.ErrNotExist) {
		return "", 0, pipeline.Errorf(pipeline.CodeNotFound, "organization not found")
	}
	dir := s.m.filesDir(orgID)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", 0, err
	}
	tmp, err := os.CreateTemp(dir, tmpPrefix+"*")
	if err != nil {
		return "", 0, err
	}
	done := false
	defer func() {
		if !done {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(ctxReader{ctx, r}, limit+1))
	if err != nil {
		return "", 0, err
	}
	if n > limit {
		return "", 0, files.TooLarge(limit)
	}
	if err := tmp.Sync(); err != nil {
		return "", 0, err
	}
	if err := tmp.Close(); err != nil {
		return "", 0, err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if err := os.Chmod(tmp.Name(), 0o640); err != nil {
		return "", 0, err
	}
	if err := os.Rename(tmp.Name(), filepath.Join(dir, sum)); err != nil {
		return "", 0, err
	}
	done = true
	if err := syncDir(dir); err != nil {
		return "", 0, err
	}
	return sum, n, nil
}

// ctxReader stops reading once ctx is done.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}

// ---- cleanup job (AD-20, AD-25) ---------------------------------------------------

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
	rows, err := q.QueryContext(ctx, query, orgID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			return err
		}
		fn(b)
	}
	return rows.Err()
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

func (m *Manager) cleanupOrgFiles(ctx context.Context, q Querier, orgID string, now time.Time, grace time.Duration) (int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT file_id, sha256, unreferenced_since FROM file WHERE org_id = ?`, orgID)
	if err != nil {
		return 0, err
	}
	var list []fileRow
	for rows.Next() {
		var r fileRow
		if err := rows.Scan(&r.id, &r.sha, &r.since); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var deleted int64
	gone := map[string]bool{}
	if len(list) > 0 {
		refs, err := referencedFiles(ctx, q, orgID)
		if err != nil {
			return 0, err
		}
		cutoff := now.Add(-grace)
		for _, r := range list {
			switch {
			case refs[r.id]:
				if r.since.Valid {
					if _, err := q.ExecContext(ctx, `UPDATE file SET unreferenced_since = NULL WHERE org_id = ? AND file_id = ?`, orgID, r.id); err != nil {
						return 0, err
					}
				}
			case !r.since.Valid:
				if _, err := q.ExecContext(ctx, `UPDATE file SET unreferenced_since = ? WHERE org_id = ? AND file_id = ?`, fmtTime(now), orgID, r.id); err != nil {
					return 0, err
				}
			default:
				since, err := parseTime(r.since.String)
				if err != nil || since.After(cutoff) {
					continue
				}
				if _, err := q.ExecContext(ctx, `DELETE FROM file WHERE org_id = ? AND file_id = ?`, orgID, r.id); err != nil {
					return 0, err
				}
				deleted++
				gone[r.sha] = true
			}
		}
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
	// Blobs no row names (an upload whose row never committed) and
	// abandoned temporary files, once older than grace.
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return deleted, nil
	}
	if err != nil {
		return deleted, err
	}
	cutoff := now.Add(-grace)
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
