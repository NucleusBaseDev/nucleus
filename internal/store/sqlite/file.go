package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" driver

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// dbFile is one open database file: exactly one write connection plus a small
// read pool (AD-27).
type dbFile struct {
	ref    pipeline.FileRef
	path   string
	writer *sql.DB
	reader *sql.DB

	// Guarded by Manager.mu.
	refs     int
	lastUsed time.Time
}

// dsn builds the connection string. The pragmas run on every new connection.
func dsn(path string, o Options, readOnly bool) string {
	q := url.Values{}
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(FULL)")
	q.Add("_pragma", "foreign_keys(ON)")
	q.Add("_pragma", fmt.Sprintf("busy_timeout(%d)", o.BusyTimeout.Milliseconds()))
	q.Add("_pragma", fmt.Sprintf("cache_size(-%d)", o.CacheSizeKiB))
	if readOnly {
		q.Add("_pragma", "query_only(1)")
	} else {
		// Every write transaction is BEGIN IMMEDIATE.
		q.Set("_txlock", "immediate")
	}
	return fileURI(path) + "?" + q.Encode()
}

// fileURI is path as a SQLite file: URI, percent-escaped so a data dir
// containing '?', '#' or '%' cannot be read as query parameters. A Windows
// path (C:\data\org.db) becomes file:///C:/data/org.db, the form SQLite
// documents for drive letters; other paths are unchanged.
func fileURI(path string) string {
	p := filepath.ToSlash(path)
	if filepath.VolumeName(path) != "" && !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String()
}

// openFile opens path, migrates it to the newest schema for ref.Kind and
// starts its read pool.
func openFile(ctx context.Context, ref pipeline.FileRef, path string, o Options) (*dbFile, error) {
	w, err := sql.Open("sqlite", dsn(path, o, false))
	if err != nil {
		return nil, err
	}
	w.SetMaxOpenConns(1)
	w.SetMaxIdleConns(1)
	w.SetConnMaxLifetime(0)
	w.SetConnMaxIdleTime(0)
	if err := w.PingContext(ctx); err != nil {
		_ = w.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	if err := migrate(ctx, w, ref.Kind); err != nil {
		_ = w.Close()
		return nil, err
	}
	r, err := sql.Open("sqlite", dsn(path, o, true))
	if err != nil {
		_ = w.Close()
		return nil, err
	}
	r.SetMaxOpenConns(o.ReadPoolSize)
	r.SetMaxIdleConns(o.ReadPoolSize)
	return &dbFile{ref: ref, path: path, writer: w, reader: r}, nil
}

func (f *dbFile) close() error {
	rerr := f.reader.Close()
	if err := f.writer.Close(); err != nil {
		return err
	}
	return rerr
}
