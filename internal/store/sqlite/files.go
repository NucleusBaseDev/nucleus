package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// Ports of internal/files (AD-20): the write port on one org file, and the
// read-side Store and BlobStore. Blobs live in data/orgs/<org_id>/files/<sha256>.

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

func scanFile(sc scanner) (files.File, error) {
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
	f, err := private.Open(path)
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
	if err := private.MkdirAll(dir, 0o750); err != nil {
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
	if err := private.Rename(tmp.Name(), filepath.Join(dir, sum)); err != nil {
		return "", 0, err
	}
	done = true
	if err := private.SyncDir(dir); err != nil {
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
