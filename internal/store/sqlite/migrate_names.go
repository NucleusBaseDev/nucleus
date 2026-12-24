package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"golang.org/x/text/unicode/norm"
)

// refoldFolderNames sets every folder's name_fold with kb.FoldName.
func refoldFolderNames(ctx context.Context, tx *sql.Tx) error {
	folds := map[string]string{}
	err := eachRow(ctx, tx, func(row scanner) error {
		var id, name string
		if err := row.Scan(&id, &name); err != nil {
			return err
		}
		folds[id] = kb.FoldName(name)
		return nil
	}, `SELECT folder_id, name FROM folder`)
	if err != nil {
		return err
	}
	for id, fold := range folds {
		if _, err := tx.ExecContext(ctx, `UPDATE folder SET name_fold = ? WHERE folder_id = ?`, fold, id); err != nil {
			return err
		}
	}
	return nil
}

// canonicalLimitedName mirrors the write paths' NFC and invisible-edge trimming.
func canonicalLimitedName(name string) string {
	invisible := func(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) }
	original := strings.TrimFunc(norm.NFC.String(name), invisible)
	chars := []rune(original)
	if len(chars) > 50 {
		chars = chars[:50]
	}
	result := strings.TrimFunc(string(chars), invisible)
	if result == "" && original != "" {
		for _, r := range original {
			if !invisible(r) {
				return string(r)
			}
		}
	}
	return result
}

// limitNames preserves item identities while shortening existing names.
func limitNames(ctx context.Context, tx *sql.Tx) error {
	for _, t := range []limitedTable{
		{"folder", "folder_id", "parent_id", "folder_sibling_name",
			`CREATE UNIQUE INDEX folder_sibling_name ON folder (parent_id, name_fold) WHERE parent_id IS NOT NULL AND trash_unit_id IS NULL`},
		{"page", "page_id", "folder_id", "page_folder_name",
			`CREATE UNIQUE INDEX page_folder_name ON page (folder_id, name_fold) WHERE trash_unit_id IS NULL`},
	} {
		if err := limitSiblingNames(ctx, tx, t); err != nil {
			return err
		}
	}
	return limitTitles(ctx, tx)
}

// limitedTable is a table whose names are unique among siblings, with the
// index that keeps them so.
type limitedTable struct{ table, id, parent, index, createIndex string }

type limitedRow struct {
	id, parent, name string
	live             bool
}

func (r limitedRow) overlong() bool { return len([]rune(norm.NFC.String(r.name))) > 50 }

// siblingNames holds folded names by parent.
type siblingNames map[string]map[string]bool

func (s siblingNames) add(parent, fold string) {
	if s[parent] == nil {
		s[parent] = map[string]bool{}
	}
	s[parent][fold] = true
}

// limitSiblingNames shortens the names of one table. The original valid
// sibling names are reserved so generated suffixes cannot take a name that
// was already occupied.
func limitSiblingNames(ctx context.Context, tx *sql.Tx, t limitedTable) error {
	all, err := queryRows(ctx, tx, func(row scanner) (r limitedRow, err error) {
		err = row.Scan(&r.id, &r.parent, &r.name, &r.live)
		return r, err
	}, fmt.Sprintf(`SELECT %s, COALESCE(%s,''), name, trash_unit_id IS NULL FROM %s ORDER BY created_at, %s`, t.id, t.parent, t.table, t.id))
	if err != nil {
		return err
	}
	reserved, used := siblingNames{}, siblingNames{}
	for _, r := range all {
		if r.live && !r.overlong() {
			reserved.add(r.parent, kb.FoldName(canonicalLimitedName(r.name)))
		}
	}
	// Renamed one at a time, two siblings can share a name for a moment.
	if _, err := tx.ExecContext(ctx, "DROP INDEX "+t.index); err != nil {
		return err
	}
	for _, r := range all {
		name := canonicalLimitedName(r.name)
		if r.live {
			name = freeSiblingName(r, name, used[r.parent], reserved[r.parent])
			used.add(r.parent, kb.FoldName(name))
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("UPDATE %s SET name = ?, name_fold = ? WHERE %s = ?", t.table, t.id), name, kb.FoldName(name), r.id); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, t.createIndex)
	return err
}

// freeSiblingName returns name, or name with the first number that makes it
// free when a sibling has it. Only a shortened name gives way to a reserved
// one: a row that was valid reserved its own.
func freeSiblingName(r limitedRow, name string, used, reserved map[string]bool) string {
	fold := kb.FoldName(name)
	if !used[fold] && (!r.overlong() || !reserved[fold]) {
		return name
	}
	for n := 1; ; n++ {
		suffix := strconv.Itoa(n)
		prefix := []rune(name)
		if len(prefix) > 50-len(suffix) {
			prefix = prefix[:50-len(suffix)]
		}
		numbered := string(prefix) + suffix
		fold = kb.FoldName(numbered)
		if !used[fold] && !reserved[fold] {
			return numbered
		}
	}
}

// limitTitles shortens issue titles, which need not be unique.
func limitTitles(ctx context.Context, tx *sql.Tx) error {
	titles := map[string]string{}
	err := eachRow(ctx, tx, func(row scanner) error {
		var id, title string
		if err := row.Scan(&id, &title); err != nil {
			return err
		}
		if len([]rune(norm.NFC.String(title))) > 50 {
			titles[id] = canonicalLimitedName(title)
		}
		return nil
	}, `SELECT issue_id, title FROM issue`)
	if err != nil {
		return err
	}
	for id, title := range titles {
		if _, err := tx.ExecContext(ctx, `UPDATE issue SET title = ? WHERE issue_id = ?`, title, id); err != nil {
			return err
		}
	}
	return nil
}
