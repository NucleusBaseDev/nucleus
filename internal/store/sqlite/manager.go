// Package sqlite is the storage layer: the file manager for data/instance.db
// and data/orgs/<org_id>.db, their pragmas and connection pools, the embedded
// migrations, and the implementations of the pipeline and module ports
// (AD-3, AD-27). It is the only package that imports database/sql.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/store/sqlite/private"
)

// Options tunes the file manager. Zero values take the defaults.
type Options struct {
	// IdleTimeout closes an org file unused for this long. Default 5m.
	IdleTimeout time.Duration
	// CacheSizeKiB caps each file's page cache. Default 2048 (2 MiB).
	CacheSizeKiB int
	// ReadPoolSize is the read connections per open file. Default 4.
	ReadPoolSize int
	// BusyTimeout is the SQLite busy_timeout. Default 5s.
	BusyTimeout time.Duration
}

func (o Options) withDefaults() Options {
	if o.IdleTimeout <= 0 {
		o.IdleTimeout = 5 * time.Minute
	}
	if o.CacheSizeKiB <= 0 {
		o.CacheSizeKiB = 2048
	}
	if o.ReadPoolSize <= 0 {
		o.ReadPoolSize = 4
	}
	if o.BusyTimeout <= 0 {
		o.BusyTimeout = 5 * time.Second
	}
	return o
}

// Manager owns every open database file.
type Manager struct {
	dir  string
	opts Options

	mu       sync.Mutex
	instance *dbFile
	orgs     map[string]*dbFile
	closed   bool

	stop chan struct{}
	done chan struct{}
}

var _ pipeline.Store = (*Manager)(nil)

// orgIDPattern is a lowercase UUID. It keeps org ids from naming paths.
var orgIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Open prepares dataDir (creating it, orgs/ and instance.db on first start),
// migrates instance.db and starts the idle closer.
func Open(ctx context.Context, dataDir string, opts Options) (*Manager, error) {
	opts = opts.withDefaults()
	dir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	if err := checkRestore(dir); err != nil {
		return nil, err
	}
	if err := private.MkdirAll(filepath.Join(dir, "orgs"), 0o750); err != nil {
		return nil, err
	}
	inst, err := openFile(ctx, pipeline.InstanceFile(), filepath.Join(dir, "instance.db"), opts)
	if err != nil {
		return nil, err
	}
	m := &Manager{
		dir:      dir,
		opts:     opts,
		instance: inst,
		orgs:     map[string]*dbFile{},
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
	go m.idleLoop()
	return m, nil
}

// Dir is the absolute data directory.
func (m *Manager) Dir() string { return m.dir }

func (m *Manager) orgPath(id string) string { return OrgFilePath(m.dir, id, "active") }

// CreateOrgFile creates and migrates data/orgs/<id>.db and its files/
// directory. It is the first, idempotent step of creating an organization
// (AD-2); the registry row follows in instance.db.
func (m *Manager) CreateOrgFile(ctx context.Context, id string) error {
	if !orgIDPattern.MatchString(id) {
		return pipeline.Errorf(pipeline.CodeValidation, "invalid org id")
	}
	if err := private.MkdirAll(filepath.Join(m.dir, "orgs", id, "files"), 0o750); err != nil {
		return err
	}
	f, err := m.acquire(ctx, pipeline.OrgFile(id), true)
	if err != nil {
		return err
	}
	m.release(f)
	return nil
}

// Begin opens the write transaction for file (pipeline.Store).
func (m *Manager) Begin(ctx context.Context, file pipeline.FileRef) (pipeline.Tx, error) {
	f, err := m.acquire(ctx, file, false)
	if err != nil {
		return nil, err
	}
	sqlTx, err := f.writer.BeginTx(ctx, nil) // BEGIN IMMEDIATE via _txlock
	if err != nil {
		m.release(f)
		return nil, err
	}
	return &tx{sql: sqlTx, file: file, m: m, release: func() { m.release(f) }}, nil
}

// Read runs fn in a read-only transaction on a read connection of file, so
// every statement in fn sees one snapshot.
func (m *Manager) Read(ctx context.Context, file pipeline.FileRef, fn func(Querier) error) error {
	f, err := m.acquire(ctx, file, false)
	if err != nil {
		return err
	}
	defer m.release(f)
	rtx, err := f.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer rtx.Rollback()
	if err := fn(rtx); err != nil {
		return err
	}
	return rtx.Commit()
}

// acquire returns the open file for ref, opening an org file on first use.
// The caller must release it.
func (m *Manager) acquire(ctx context.Context, ref pipeline.FileRef, create bool) (*dbFile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, pipeline.Errorf(pipeline.CodeUnavailable, "store closed")
	}
	var f *dbFile
	switch ref.Kind {
	case pipeline.FileInstance:
		f = m.instance
	case pipeline.FileOrg:
		if !orgIDPattern.MatchString(ref.OrgID) {
			return nil, pipeline.Errorf(pipeline.CodeNotFound, "organization not found")
		}
		f = m.orgs[ref.OrgID]
		if f == nil {
			path := m.orgPath(ref.OrgID)
			if !create {
				if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
					return nil, pipeline.Errorf(pipeline.CodeNotFound, "organization not found")
				} else if err != nil {
					return nil, err
				}
			}
			// Opening holds m.mu: org opens are rare and the first one migrates.
			var err error
			if f, err = openFile(ctx, ref, path, m.opts); err != nil {
				return nil, err
			}
			m.orgs[ref.OrgID] = f
		}
	default:
		return nil, fmt.Errorf("sqlite: unknown file kind %q", ref.Kind)
	}
	f.refs++
	f.lastUsed = time.Now()
	return f, nil
}

func (m *Manager) release(f *dbFile) {
	m.mu.Lock()
	f.refs--
	f.lastUsed = time.Now()
	m.mu.Unlock()
}

// isOpen reports whether an org file is currently open.
func (m *Manager) isOpen(orgID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.orgs[orgID]
	return ok
}

func (m *Manager) idleLoop() {
	defer close(m.done)
	interval := m.opts.IdleTimeout / 4
	if interval < 10*time.Millisecond {
		interval = 10 * time.Millisecond
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			return
		case now := <-t.C:
			m.closeIdle(now)
		}
	}
}

// closeIdle closes org files with no users that have been idle past the
// timeout. instance.db stays open.
func (m *Manager) closeIdle(now time.Time) {
	m.mu.Lock()
	var idle []*dbFile
	for id, f := range m.orgs {
		if f.refs == 0 && now.Sub(f.lastUsed) >= m.opts.IdleTimeout {
			idle = append(idle, f)
			delete(m.orgs, id)
		}
	}
	m.mu.Unlock()
	for _, f := range idle {
		_ = f.close()
	}
}

// Close closes every file. In-flight transactions should be finished first.
func (m *Manager) Close() error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	files := []*dbFile{m.instance}
	for _, f := range m.orgs {
		files = append(files, f)
	}
	m.orgs = nil
	m.mu.Unlock()
	close(m.stop)
	<-m.done
	var errs []error
	for _, f := range files {
		errs = append(errs, f.close())
	}
	return errors.Join(errs...)
}

// DataEpoch returns the persistent data identity and the last restore time
// (zero until the first restore).
func (m *Manager) DataEpoch(ctx context.Context) (string, time.Time, error) {
	var epoch string
	var stamp sql.NullString
	err := m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		return q.QueryRowContext(ctx, "SELECT epoch, restored_at FROM data_epoch WHERE singleton = 1").Scan(&epoch, &stamp)
	})
	var restored time.Time
	if err == nil && stamp.Valid {
		restored, err = time.Parse(time.RFC3339Nano, stamp.String)
	}
	return epoch, restored, err
}
