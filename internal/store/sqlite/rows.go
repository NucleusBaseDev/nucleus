package sqlite

import (
	"context"
	"errors"
)

// Every query of more than one row is read here, so no caller can forget to
// close the rows or to check whether the read reached the end: without that
// check, a read that stops part-way passes as complete.

// scanner is one row: a *sql.Row, or the current row of a query.
type scanner interface{ Scan(dest ...any) error }

// errStopRows ends eachRow early, without an error, when its function
// returns it.
var errStopRows = errors.New("sqlite: stop reading rows")

// eachRow runs query and calls fn on its rows one at a time, keeping none:
// for a read that fills a map, ends early or is too large to hold. The rows
// are open while fn runs, so fn runs no SQL on q. They are closed when
// eachRow returns.
func eachRow(ctx context.Context, q Querier, fn func(scanner) error, query string, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := fn(rows); err != nil {
			if errors.Is(err, errStopRows) {
				return nil
			}
			return err
		}
	}
	return rows.Err()
}

// queryRows returns what scan makes of each row of query, in order: nil when
// there are none, and nil with the error when the read fails part-way. A read
// that ends early uses eachRow: scan must not return errStopRows.
func queryRows[T any](ctx context.Context, q Querier, scan func(scanner) (T, error), query string, args ...any) ([]T, error) {
	var out []T
	err := eachRow(ctx, q, func(row scanner) error {
		v, err := scan(row)
		if err != nil {
			return err
		}
		out = append(out, v)
		return nil
	}, query, args...)
	if err != nil {
		return nil, err
	}
	return out, nil
}

// queryList is queryRows for a list that is empty, never nil, when there are
// no rows: JSON then has [] and not null.
func queryList[T any](ctx context.Context, q Querier, scan func(scanner) (T, error), query string, args ...any) ([]T, error) {
	out, err := queryRows(ctx, q, scan, query, args...)
	if err == nil && out == nil {
		out = []T{}
	}
	return out, err
}

// scanText scans a row of one text column.
func scanText(row scanner) (string, error) {
	var s string
	err := row.Scan(&s)
	return s, err
}
