package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"strings"
)

var (
	sqlGaps       = regexp.MustCompile(`\s+`)
	sqlPunctuated = regexp.MustCompile(`\s*([(),])\s*`)
	sqlQuotedName = regexp.MustCompile(`"([a-z_][a-z0-9_]*)"`)
)

// schemaLines is the schema of a file, a line for each object: its table, its
// kind and the SQL that makes it, without comments, spacing or the quotes
// SQLite adds to a renamed table. Objects of one table stay in the order they
// were made: SQLite chooses between equal indexes by it.
func schemaLines(ctx context.Context, q Querier) ([]string, error) {
	return queryRows(ctx, q, func(row scanner) (string, error) {
		var table, kind, name string
		var text sql.NullString
		err := row.Scan(&table, &kind, &name, &text)
		if !text.Valid {
			text.String = "(automatic) " + name
		}
		return fmt.Sprintf("%s %s: %s", table, kind, plainSQL(text.String)), err
	}, `SELECT tbl_name, type, name, sql FROM main.sqlite_schema ORDER BY tbl_name, type, rowid`)
}

// plainSQL drops comments and spacing outside quoted text.
func plainSQL(text string) string {
	var out strings.Builder
	for text != "" {
		code, rest, quoted := strings.Cut(text, "'")
		if dash := strings.Index(code, "--"); dash >= 0 {
			_, after, _ := strings.Cut(text[dash:], "\n")
			out.WriteString(plainCode(text[:dash] + " "))
			text = after
			continue
		}
		out.WriteString(plainCode(code))
		if !quoted {
			break
		}
		value, after, _ := strings.Cut(rest, "'")
		out.WriteString("'" + value + "'")
		text = after
	}
	return strings.TrimSpace(sqlPunctuated.ReplaceAllString(out.String(), "$1"))
}

func plainCode(code string) string {
	return sqlQuotedName.ReplaceAllString(sqlGaps.ReplaceAllString(code, " "), "$1")
}
