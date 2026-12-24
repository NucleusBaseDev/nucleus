package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// oneConnection is a database with a single connection, so rows left open
// block the next query until the test's context ends.
func oneConnection(t *testing.T) (context.Context, *sql.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	db, err := sql.Open("sqlite", dsn(filepath.Join(t.TempDir(), "rows.db"), Options{}.withDefaults(), false))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	return ctx, db
}

// checkRowsClosed fails when an earlier read still holds the connection.
func checkRowsClosed(ctx context.Context, t *testing.T, db *sql.DB) {
	t.Helper()
	var one int
	if err := db.QueryRowContext(ctx, `SELECT 1`).Scan(&one); err != nil {
		t.Fatalf("query after the read = %v: its rows were left open", err)
	}
}

const threeRows = `SELECT 'a' UNION ALL SELECT 'b' UNION ALL SELECT 'c'`

func TestQueryRows(t *testing.T) {
	refused := errors.New("refused")
	refuseB := func(row scanner) (string, error) {
		s, err := scanText(row)
		if s == "b" {
			return s, refused
		}
		return s, err
	}
	for _, c := range []struct {
		name, query string
		args        []any
		scan        func(scanner) (string, error)
		want        []string
		wantErr     string
	}{
		{"all rows in order", threeRows, nil, scanText, []string{"a", "b", "c"}, ""},
		{"arguments", `SELECT ? UNION ALL SELECT ?`, []any{"x", "y"}, scanText, []string{"x", "y"}, ""},
		{"no rows", `SELECT 'a' WHERE 0`, nil, scanText, nil, ""},
		{"bad query", `SELECT nothing`, nil, scanText, nil, "nothing"},
		{"a read that fails part-way", `SELECT 'x' || boom FROM ` + failsOnRow2, nil, scanText, nil, partialReadError},
		{"a column that does not scan", `SELECT 'a' UNION ALL SELECT NULL`, nil, scanText, nil, "NULL"},
		{"a scan function that refuses a row", threeRows, nil, refuseB, nil, refused.Error()},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, db := oneConnection(t)
			check := func(what string, got []string, err error) {
				t.Helper()
				checkRowsClosed(ctx, t, db)
				if c.wantErr != "" {
					if err == nil || !strings.Contains(err.Error(), c.wantErr) || got != nil {
						t.Fatalf("%s = %q, %v; want no rows and the error %q", what, got, err, c.wantErr)
					}
					return
				}
				if err != nil || !slices.Equal(got, c.want) {
					t.Fatalf("%s = %q, %v; want %q", what, got, err, c.want)
				}
			}
			rows, err := queryRows(ctx, db, c.scan, c.query, c.args...)
			check("queryRows", rows, err)
			if c.want == nil && rows != nil {
				t.Fatalf("queryRows = %#v, want nil", rows)
			}
			list, err := queryList(ctx, db, c.scan, c.query, c.args...)
			check("queryList", list, err)
			if err == nil && list == nil {
				t.Fatal("queryList = nil, want a list")
			}
		})
	}
}

func TestEachRow(t *testing.T) {
	refused := errors.New("refused")
	for _, c := range []struct {
		name, query string
		atB         error // what the function returns for row "b"
		want        string
		wantErr     string
	}{
		{"every row", threeRows, nil, "abc", ""},
		{"no rows", `SELECT 'a' WHERE 0`, nil, "", ""},
		{"stopped", threeRows, errStopRows, "ab", ""},
		{"refused", threeRows, refused, "ab", refused.Error()},
		{"a read that fails part-way", `SELECT 'x' || boom FROM ` + failsOnRow2, nil, "x", partialReadError},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, db := oneConnection(t)
			var got string
			err := eachRow(ctx, db, func(row scanner) error {
				s, err := scanText(row)
				got += s
				if s == "b" {
					return c.atB
				}
				return err
			}, c.query)
			checkRowsClosed(ctx, t, db)
			if got != c.want {
				t.Errorf("rows = %q, want %q", got, c.want)
			}
			if (err == nil) != (c.wantErr == "") || err != nil && !strings.Contains(err.Error(), c.wantErr) {
				t.Errorf("error = %v, want %q", err, c.wantErr)
			}
		})
	}
}

// A context cancelled before or during a read fails it: the rows read so far
// are never returned as all of them.
func TestRowsCancelled(t *testing.T) {
	ctx, db := oneConnection(t)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if rows, err := queryRows(cancelled, db, scanText, threeRows); !errors.Is(err, context.Canceled) || rows != nil {
		t.Fatalf("cancelled before = %q, %v", rows, err)
	}
	checkRowsClosed(ctx, t, db)

	during, cancel := context.WithCancel(ctx)
	defer cancel()
	// Endless, so only the cancelled context can end the read.
	rows, err := queryRows(during, db, func(row scanner) (int, error) {
		cancel()
		var n int
		err := row.Scan(&n)
		if errors.Is(err, context.Canceled) {
			err = nil // leave it to the read itself to notice
		}
		return n, err
	}, `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n) SELECT i FROM n`)
	if !errors.Is(err, context.Canceled) || rows != nil {
		t.Fatalf("cancelled during = %d rows, %v", len(rows), err)
	}
	checkRowsClosed(ctx, t, db)
}
